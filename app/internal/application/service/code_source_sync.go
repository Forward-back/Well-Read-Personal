package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	werrors "gaze/internal/errors"
	"gaze/internal/logger"
	"gaze/internal/types"
)

const (
	codeSourceTaskMaxRetry        = 2
	codeSourceTaskTimeout         = 30 * time.Minute
	codeSourceTaskLeaseWindow     = 2 * time.Minute
	codeSourceTaskHeartbeatPeriod = 20 * time.Second
	codeSourceProgressWriteEvery  = time.Second
	codeSourceFailedFilesLimit    = 20
)

func codeSourceTaskView(task *types.CodeSourceSyncTask) *types.CodeSourceSyncTaskView {
	if task == nil {
		return nil
	}
	view := &types.CodeSourceSyncTaskView{
		ID:              task.ID,
		TaskID:          task.ID,
		KnowledgeBaseID: task.KnowledgeBaseID,
		SourceKey:       task.SourceKey,
		Status:          task.Status,
		Stage:           task.Stage,
		FilesDone:       task.FilesDone,
		FilesTotal:      task.FilesTotal,
		Error:           task.Error,
		Attempt:         task.Attempt,
		CreatedAt:       task.CreatedAt,
		StartedAt:       task.StartedAt,
		FinishedAt:      task.FinishedAt,
		HeartbeatAt:     task.HeartbeatAt,
		UpdatedAt:       task.UpdatedAt,
	}
	if task.Result != "" {
		var result types.CodeSourceSyncResult
		if err := json.Unmarshal([]byte(task.Result), &result); err == nil {
			view.Result = &result
		}
	}
	return view
}

// StartCodeSourceSync validates the request shape, computes the source key and
// admits an async sync task. It never stats a local path or clones a repo: the
// worker does all slow work. When an active task for the same source exists,
// it is returned as existing so the caller can answer 409.
func (s *knowledgeService) StartCodeSourceSync(
	ctx context.Context, kbID string, req *types.CodeSourceRequest,
) (*types.CodeSourceSyncTaskView, *types.CodeSourceSyncTaskView, error) {
	if s.codeSourceTasks == nil {
		return nil, nil, werrors.NewInternalServerError("code source sync tasks unavailable")
	}
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok || tenantID == 0 {
		return nil, nil, werrors.NewUnauthorizedError("Authentication required")
	}
	sourceKey, err := codeSourceKey(req)
	if err != nil {
		return nil, nil, err
	}
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		return nil, nil, err
	}
	if kb == nil {
		return nil, nil, werrors.NewNotFoundError("知识库不存在")
	}

	if existing, err := s.codeSourceTasks.FindActive(ctx, tenantID, kbID, sourceKey); err != nil {
		return nil, nil, err
	} else if existing != nil {
		return nil, codeSourceTaskView(existing), nil
	}

	now := time.Now()
	task := &types.CodeSourceSyncTask{
		ID:              uuid.NewString(),
		TenantID:        tenantID,
		KnowledgeBaseID: kbID,
		SourceKey:       sourceKey,
		Status:          types.CodeSourceTaskPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.codeSourceTasks.Create(ctx, task); err != nil {
		// The partial unique index serializes concurrent admissions for the same
		// source; surface the winner as an existing task instead of an error.
		if existing, findErr := s.codeSourceTasks.FindActive(ctx, tenantID, kbID, sourceKey); findErr == nil && existing != nil {
			return nil, codeSourceTaskView(existing), nil
		}
		return nil, nil, err
	}

	payload := types.CodeSourceSyncPayload{
		TenantID:        tenantID,
		KnowledgeBaseID: kbID,
		TaskID:          task.ID,
		Request:         *req,
		Initiator:       types.TaskInitiatorFromContext(ctx),
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		s.markCodeSourceTaskEnqueueFailed(ctx, task, err)
		return nil, nil, err
	}
	asynqTask := asynq.NewTask(types.TypeCodeSourceSync, payloadBytes,
		asynq.Queue(types.QueueCodeSync),
		asynq.TaskID(task.ID),
		asynq.MaxRetry(codeSourceTaskMaxRetry),
		asynq.Timeout(codeSourceTaskTimeout),
		asynq.Retention(7*24*time.Hour),
	)
	if _, err := s.task.Enqueue(asynqTask); err != nil {
		s.markCodeSourceTaskEnqueueFailed(ctx, task, err)
		return nil, nil, fmt.Errorf("enqueue code source sync task: %w", err)
	}
	return codeSourceTaskView(task), nil, nil
}

func (s *knowledgeService) markCodeSourceTaskEnqueueFailed(
	ctx context.Context, task *types.CodeSourceSyncTask, enqueueErr error,
) {
	now := time.Now()
	task.Status = types.CodeSourceTaskFailed
	task.Error = "enqueue failed: " + enqueueErr.Error()
	task.FinishedAt = &now
	task.UpdatedAt = now
	if err := s.codeSourceTasks.Update(ctx, task); err != nil {
		logger.Warnf(ctx, "[code-source] mark task %s failed after enqueue error failed: %v", task.ID, err)
	}
}

// GetCodeSourceSyncTask returns one task belonging to the knowledge base.
func (s *knowledgeService) GetCodeSourceSyncTask(
	ctx context.Context, kbID, taskID string,
) (*types.CodeSourceSyncTaskView, error) {
	if s.codeSourceTasks == nil {
		return nil, werrors.NewInternalServerError("code source sync tasks unavailable")
	}
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok || tenantID == 0 {
		return nil, werrors.NewUnauthorizedError("Authentication required")
	}
	task, err := s.codeSourceTasks.GetByID(ctx, tenantID, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil || task.KnowledgeBaseID != kbID {
		return nil, werrors.NewNotFoundError("同步任务不存在")
	}
	return codeSourceTaskView(task), nil
}

// GetLatestCodeSourceSyncTask returns the most recent task for the knowledge
// base so the dialog can re-attach to an in-progress sync after reopening.
func (s *knowledgeService) GetLatestCodeSourceSyncTask(
	ctx context.Context, kbID string,
) (*types.CodeSourceSyncTaskView, error) {
	if s.codeSourceTasks == nil {
		return nil, werrors.NewInternalServerError("code source sync tasks unavailable")
	}
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok || tenantID == 0 {
		return nil, werrors.NewUnauthorizedError("Authentication required")
	}
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		return nil, err
	}
	if kb == nil {
		return nil, werrors.NewNotFoundError("知识库不存在")
	}
	task, err := s.codeSourceTasks.GetLatestForKB(ctx, tenantID, kbID)
	if err != nil {
		return nil, err
	}
	return codeSourceTaskView(task), nil
}

func codeSourceRetryCount(ctx context.Context) int {
	if retried, ok := asynq.GetRetryCount(ctx); ok {
		return retried
	}
	if retried, _, ok := types.TaskRetryMetadataFromContext(ctx); ok {
		return retried
	}
	return 0
}

func isCodeSourceValidationError(err error) bool {
	var appErr *werrors.AppError
	return errors.As(err, &appErr) && appErr.Code == werrors.ErrValidation
}

// ProcessCodeSourceSync executes one async code-source sync task. State lives
// in code_source_sync_tasks so Lite mode without Redis exposes the same
// progress. A retryable failure leaves the row pending (holding the per-source
// unique slot) and returns the error for the executor to retry.
func (s *knowledgeService) ProcessCodeSourceSync(ctx context.Context, t *asynq.Task) error {
	if s.codeSourceTasks == nil {
		return fmt.Errorf("code source sync tasks unavailable: %w", asynq.SkipRetry)
	}
	var payload types.CodeSourceSyncPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("invalid code source sync payload: %v: %w", err, asynq.SkipRetry)
	}
	if payload.TenantID == 0 || payload.KnowledgeBaseID == "" || payload.TaskID == "" {
		return fmt.Errorf("invalid code source sync scope: %w", asynq.SkipRetry)
	}
	ctx = payload.Initiator.Apply(ctx)
	ctx = types.WithExecutionTenant(ctx, payload.TenantID)

	task, err := s.codeSourceTasks.GetByID(ctx, payload.TenantID, payload.TaskID)
	if err != nil {
		return err
	}
	if task == nil || task.KnowledgeBaseID != payload.KnowledgeBaseID {
		return fmt.Errorf("invalid code source sync binding: %w", asynq.SkipRetry)
	}
	if task.Status == types.CodeSourceTaskSucceeded {
		return nil
	}
	if task.Status == types.CodeSourceTaskFailed && task.FinishedAt != nil {
		return nil
	}
	now := time.Now()
	if task.Status == types.CodeSourceTaskRunning && codeSourceRetryCount(ctx) == 0 &&
		task.HeartbeatAt != nil && now.Sub(*task.HeartbeatAt) < codeSourceTaskLeaseWindow {
		return fmt.Errorf("code source sync task %s is still leased by another worker", task.ID)
	}

	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, payload.KnowledgeBaseID)
	if err != nil || kb == nil {
		finishedAt := time.Now()
		task.Status = types.CodeSourceTaskFailed
		task.Error = "knowledge base not found"
		task.Stage = ""
		task.FinishedAt = &finishedAt
		task.UpdatedAt = finishedAt
		if updateErr := s.codeSourceTasks.Update(ctx, task); updateErr != nil {
			logger.Warnf(ctx, "[code-source] mark task %s failed: %v", task.ID, updateErr)
		}
		return fmt.Errorf("code source knowledge base %s not found: %w", payload.KnowledgeBaseID, asynq.SkipRetry)
	}

	task.Attempt++
	task.Status = types.CodeSourceTaskRunning
	task.Stage = types.CodeSourceStageScanning
	task.Error = ""
	task.FilesDone = 0
	task.FilesTotal = 0
	task.HeartbeatAt = &now
	task.UpdatedAt = now
	if task.StartedAt == nil {
		task.StartedAt = &now
	}
	if err := s.codeSourceTasks.Update(ctx, task); err != nil {
		return err
	}

	hbCtx := context.WithoutCancel(ctx)
	hbDone := make(chan struct{})
	hbExited := make(chan struct{})
	var progressMu sync.Mutex
	go func() {
		defer close(hbExited)
		ticker := time.NewTicker(codeSourceTaskHeartbeatPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-hbDone:
				return
			case <-ticker.C:
				at := time.Now()
				// Serialize heartbeat writes with progress writes so Lite SQLite
				// deployments never see two writers on the same task row.
				progressMu.Lock()
				err := s.codeSourceTasks.TouchHeartbeat(hbCtx, task.ID, at)
				progressMu.Unlock()
				if err != nil {
					logger.Warnf(hbCtx, "[code-source] heartbeat task %s failed: %v", task.ID, err)
				}
			}
		}
	}()

	startedAt := now
	lastWrite := time.Time{}
	progress := func(stage string, done, total int) {
		progressMu.Lock()
		defer progressMu.Unlock()
		at := time.Now()
		stageChanged := task.Stage != stage
		if !stageChanged && at.Sub(lastWrite) < codeSourceProgressWriteEvery && !(total > 0 && done >= total) {
			return
		}
		task.Stage = stage
		if total > 0 {
			task.FilesTotal = total
		}
		task.FilesDone = done
		task.HeartbeatAt = &at
		task.UpdatedAt = at
		if err := s.codeSourceTasks.Update(ctx, task); err != nil {
			logger.Warnf(ctx, "[code-source] persist progress task %s failed: %v", task.ID, err)
		}
		lastWrite = at
	}

	result, execErr := s.executeCodeSourceSync(ctx, payload.KnowledgeBaseID, &payload.Request, progress)
	close(hbDone)
	<-hbExited

	finishedAt := time.Now()
	if result != nil {
		result.DurationMs = finishedAt.Sub(startedAt).Milliseconds()
		if len(result.FailedFiles) > codeSourceFailedFilesLimit {
			result.FailedFiles = result.FailedFiles[:codeSourceFailedFilesLimit]
		}
		if encoded, marshalErr := json.Marshal(result); marshalErr == nil {
			task.Result = string(encoded)
		}
	}

	fatal := execErr != nil && isCodeSourceValidationError(execErr)
	switch {
	case execErr == nil:
		task.Status = types.CodeSourceTaskSucceeded
		task.Error = ""
		task.Stage = ""
		task.FinishedAt = &finishedAt
	case fatal || !summaryTaskWillRetry(ctx):
		task.Status = types.CodeSourceTaskFailed
		task.Error = execErr.Error()
		task.Stage = ""
		task.FinishedAt = &finishedAt
	default:
		// Hold the per-source slot while waiting for the executor retry.
		task.Status = types.CodeSourceTaskPending
		task.Error = execErr.Error()
		task.Stage = ""
		task.FinishedAt = nil
	}
	task.HeartbeatAt = &finishedAt
	task.UpdatedAt = finishedAt
	if err := s.codeSourceTasks.Update(ctx, task); err != nil {
		return err
	}
	if execErr != nil {
		if fatal {
			return fmt.Errorf("%v: %w", execErr, asynq.SkipRetry)
		}
		return execErr
	}
	return nil
}
