package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"gaze/internal/agenthome"
	"gaze/internal/application/repository"
	werrors "gaze/internal/errors"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// agentPlanService owns the .gaze plan files and their database index.
type agentPlanService struct {
	home        *agenthome.Home
	plans       interfaces.AgentPlanRepository
	sessions    interfaces.SessionRepository
	docVersions interfaces.DocumentVersionService
}

// NewAgentPlanService creates the plan artifact service.
func NewAgentPlanService(
	home *agenthome.Home,
	plans interfaces.AgentPlanRepository,
	sessions interfaces.SessionRepository,
	docVersions interfaces.DocumentVersionService,
) interfaces.AgentPlanService {
	return &agentPlanService{home: home, plans: plans, sessions: sessions, docVersions: docVersions}
}

var planStepPattern = regexp.MustCompile(`(?m)^(\s*[-*]\s*\[)([ xX])(\]\s+)(.+)$`)

func parsePlanSteps(markdown string) []types.AgentPlanStep {
	matches := planStepPattern.FindAllStringSubmatch(markdown, -1)
	steps := make([]types.AgentPlanStep, 0, len(matches))
	for index, match := range matches {
		status := types.AgentPlanStepPending
		if strings.EqualFold(match[2], "x") {
			status = types.AgentPlanStepDone
		}
		steps = append(steps, types.AgentPlanStep{
			Index: index, Title: strings.TrimSpace(match[4]), Status: status,
		})
	}
	return steps
}

func setPlanStepStatus(markdown string, index int, status string) (string, error) {
	matches := planStepPattern.FindAllStringSubmatchIndex(markdown, -1)
	if index < 0 || index >= len(matches) {
		return "", werrors.NewValidationError("计划步骤不存在")
	}
	match := matches[index]
	marker := " "
	if status == types.AgentPlanStepDone {
		marker = "x"
	}
	// match[4]:match[5] is the checkbox marker group.
	updated := markdown[:match[4]] + marker + markdown[match[5]:]
	return updated, nil
}

func (s *agentPlanService) Submit(
	ctx context.Context, scope types.AgentWorkspaceScope, turn types.AgentWorkspaceTurnContext,
	req *types.SubmitPlanRequest,
) (*types.AgentPlanView, error) {
	if s.home == nil {
		return nil, fmt.Errorf("计划文件仓未配置")
	}
	userID := planCaller(ctx, scope.UserID)
	tenantID := scope.TenantID
	if turn.SessionID == "" || scope.WorkspaceID == "" {
		return nil, werrors.NewValidationError("缺少会话或工作区")
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, werrors.NewValidationError("计划内容不能为空")
	}
	steps := parsePlanSteps(content)
	if len(steps) == 0 {
		return nil, werrors.NewValidationError("计划正文至少需要一个 \"- [ ]\" 步骤")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "执行计划"
	}
	if len([]rune(title)) > 120 {
		title = string([]rune(title)[:120])
	}
	plan, err := s.plans.GetActiveDraft(ctx, tenantID, userID, turn.SessionID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if plan != nil {
		plan.Revision++
		plan.Title = title
		plan.MessageID = turn.MessageID
		plan.StepState = steps
		plan.BaseDocuments = s.baseDocuments(ctx, tenantID, scope)
		plan.Status = types.AgentPlanStatusDraft
		plan.UpdatedAt = now
	} else {
		plan = &types.AgentPlan{
			ID: uuid.NewString(), TenantID: tenantID, UserID: userID,
			WorkspaceID: scope.WorkspaceID, SessionID: turn.SessionID,
			MessageID: turn.MessageID, Title: title, Status: types.AgentPlanStatusDraft,
			Revision: 1, StepState: steps, BaseDocuments: s.baseDocuments(ctx, tenantID, scope),
			CreatedAt: now, UpdatedAt: now,
		}
	}
	path, err := s.home.EnsurePlan(scope.WorkspaceID, turn.SessionID, plan.ID, plan.Title, plan.Status, plan.Revision)
	if err != nil {
		return nil, err
	}
	plan.FilePath = path
	if err := s.home.WritePlan(scope.WorkspaceID, turn.SessionID, plan.ID, content); err != nil {
		return nil, err
	}
	_ = s.home.SnapshotRevision(scope.WorkspaceID, turn.SessionID, plan.ID, content, plan.Revision)
	if err := s.home.WriteMeta(agenthome.PlanMeta{
		ID: plan.ID, WorkspaceID: plan.WorkspaceID, SessionID: plan.SessionID,
		Title: plan.Title, Status: plan.Status, Revision: plan.Revision, UpdatedAt: now,
	}); err != nil {
		return nil, err
	}
	if plan.CreatedAt.IsZero() {
		plan.CreatedAt = now
	}
	if plan.Status == types.AgentPlanStatusDraft && plan.ID != "" {
		if _, err := s.plans.Get(ctx, tenantID, userID, plan.ID); err == nil {
			if err := s.plans.Save(ctx, plan); err != nil {
				return nil, err
			}
		} else if errors.Is(err, repository.ErrAgentPlanNotFound) {
			if err := s.plans.Create(ctx, plan); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return s.view(ctx, plan, content)
}

func (s *agentPlanService) Get(ctx context.Context, id string) (*types.AgentPlanView, error) {
	plan, content, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, plan, content)
}

func (s *agentPlanService) ListBySession(ctx context.Context, sessionID string) ([]*types.AgentPlanView, error) {
	tenantID, userID, err := planTenantUser(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.plans.ListBySession(ctx, tenantID, userID, sessionID)
	if err != nil {
		return nil, err
	}
	views := make([]*types.AgentPlanView, 0, len(rows))
	for _, row := range rows {
		content, err := s.home.ReadPlan(row.WorkspaceID, row.SessionID, row.ID)
		if err != nil {
			content = ""
		}
		view, err := s.view(ctx, row, content)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *agentPlanService) UpdateContent(ctx context.Context, id string, content string) (*types.AgentPlanView, error) {
	plan, _, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status != types.AgentPlanStatusDraft {
		return nil, werrors.NewValidationError("计划已批准，正文只读")
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, werrors.NewValidationError("计划内容不能为空")
	}
	steps := parsePlanSteps(content)
	if len(steps) == 0 {
		return nil, werrors.NewValidationError("计划正文至少需要一个 \"- [ ]\" 步骤")
	}
	if err := s.home.WritePlan(plan.WorkspaceID, plan.SessionID, plan.ID, content); err != nil {
		return nil, err
	}
	plan.StepState = steps
	if err := s.plans.Save(ctx, plan); err != nil {
		return nil, err
	}
	return s.view(ctx, plan, content)
}

func (s *agentPlanService) SaveRevision(ctx context.Context, id string) (*types.AgentPlanView, error) {
	plan, content, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status != types.AgentPlanStatusDraft {
		return nil, werrors.NewValidationError("计划已批准，正文只读")
	}
	plan.Revision++
	if err := s.home.SnapshotRevision(plan.WorkspaceID, plan.SessionID, plan.ID, content, plan.Revision); err != nil {
		return nil, err
	}
	if err := s.home.WriteMeta(agenthome.PlanMeta{
		ID: plan.ID, WorkspaceID: plan.WorkspaceID, SessionID: plan.SessionID,
		Title: plan.Title, Status: plan.Status, Revision: plan.Revision, UpdatedAt: time.Now(),
	}); err != nil {
		return nil, err
	}
	if err := s.plans.Save(ctx, plan); err != nil {
		return nil, err
	}
	return s.view(ctx, plan, content)
}

func (s *agentPlanService) Approve(
	ctx context.Context, id string, req *types.ApproveAgentPlanRequest,
) (*types.AgentPlanView, error) {
	plan, content, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status != types.AgentPlanStatusDraft {
		return nil, werrors.NewValidationError("计划不在草稿状态")
	}
	mode := strings.TrimSpace(req.ExecutionMode)
	if mode != types.AgentWriteModeApprove && mode != types.AgentWriteModeFull {
		return nil, werrors.NewValidationError("批准执行只能选择写入前确认或完全权限")
	}
	plan.Revision++
	_ = s.home.SnapshotRevision(plan.WorkspaceID, plan.SessionID, plan.ID, content, plan.Revision)
	now := time.Now()
	plan.Status = types.AgentPlanStatusApproved
	plan.ExecutionMode = mode
	plan.ApprovedAt = &now
	if err := s.home.WriteMeta(agenthome.PlanMeta{
		ID: plan.ID, WorkspaceID: plan.WorkspaceID, SessionID: plan.SessionID,
		Title: plan.Title, Status: plan.Status, Revision: plan.Revision, UpdatedAt: now,
	}); err != nil {
		return nil, err
	}
	if err := s.plans.Save(ctx, plan); err != nil {
		return nil, err
	}
	if s.sessions != nil {
		if _, err := s.sessions.UpdateAgentWorkspace(ctx, plan.TenantID, plan.UserID, plan.SessionID, "", "", nil, &mode, nil); err != nil {
			logger.Warnf(ctx, "agent plan: sync session write mode failed: %v", err)
		}
	}
	return s.view(ctx, plan, content)
}

func (s *agentPlanService) Reject(ctx context.Context, id string) (*types.AgentPlanView, error) {
	plan, content, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status != types.AgentPlanStatusDraft {
		return nil, werrors.NewValidationError("计划不在草稿状态")
	}
	plan.Status = types.AgentPlanStatusRejected
	if err := s.plans.Save(ctx, plan); err != nil {
		return nil, err
	}
	return s.view(ctx, plan, content)
}

func (s *agentPlanService) UpdateProgress(
	ctx context.Context, id string, req *types.UpdatePlanProgressRequest,
) (*types.AgentPlanView, error) {
	plan, content, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	switch plan.Status {
	case types.AgentPlanStatusApproved, types.AgentPlanStatusExecuting, types.AgentPlanStatusPaused:
	default:
		return nil, werrors.NewValidationError("计划尚未批准执行")
	}
	status := strings.TrimSpace(req.Status)
	switch status {
	case "":
		status = types.AgentPlanStepDone
	case types.AgentPlanStepPending, types.AgentPlanStepInProgress,
		types.AgentPlanStepWaiting, types.AgentPlanStepBlocked, types.AgentPlanStepDone:
	default:
		return nil, werrors.NewValidationError("无效的计划步骤状态")
	}
	updated, err := setPlanStepStatus(content, req.StepIndex, status)
	if err != nil {
		return nil, err
	}
	if err := s.home.WritePlan(plan.WorkspaceID, plan.SessionID, plan.ID, updated); err != nil {
		return nil, err
	}
	parsed := parsePlanSteps(updated)
	steps := make([]types.AgentPlanStep, len(parsed))
	for index := range parsed {
		steps[index] = parsed[index]
		if steps[index].Status == types.AgentPlanStepDone {
			continue
		}
		if index < len(plan.StepState) {
			previous := plan.StepState[index].Status
			if previous != "" && previous != types.AgentPlanStepDone {
				steps[index].Status = previous
			}
		}
	}
	if req.StepIndex >= 0 && req.StepIndex < len(steps) {
		steps[req.StepIndex].Status = status
	}
	plan.StepState = steps
	allDone := len(steps) > 0
	for _, step := range steps {
		if step.Status != types.AgentPlanStepDone {
			allDone = false
			break
		}
	}
	now := time.Now()
	if allDone {
		plan.Status = types.AgentPlanStatusExecuted
		plan.ExecutedAt = &now
	} else if plan.Status != types.AgentPlanStatusPaused {
		plan.Status = types.AgentPlanStatusExecuting
	}
	if err := s.plans.Save(ctx, plan); err != nil {
		return nil, err
	}
	return s.view(ctx, plan, updated)
}

func (s *agentPlanService) PauseBySession(ctx context.Context, sessionID string) (int64, error) {
	tenantID, userID, err := planTenantUser(ctx)
	if err != nil {
		return 0, err
	}
	return s.plans.SetPausedBySession(ctx, tenantID, userID, sessionID)
}

func (s *agentPlanService) DeleteBySession(ctx context.Context, sessionID string) error {
	tenantID, userID, err := planTenantUser(ctx)
	if err != nil {
		return err
	}
	rows, err := s.plans.ListBySession(ctx, tenantID, userID, sessionID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		_ = s.home.DeletePlan(row.WorkspaceID, row.SessionID, row.ID)
	}
	_, err = s.plans.DeleteBySession(ctx, tenantID, userID, sessionID)
	return err
}

func (s *agentPlanService) GetForExecution(
	ctx context.Context, sessionID, planID string,
) (*types.AgentPlanView, error) {
	tenantID, userID, err := planTenantUser(ctx)
	if err != nil {
		return nil, err
	}
	var plan *types.AgentPlan
	if strings.TrimSpace(planID) != "" {
		plan, err = s.plans.Get(ctx, tenantID, userID, planID)
	} else {
		plan, err = s.plans.GetLatestExecutable(ctx, tenantID, userID, sessionID)
	}
	if err != nil {
		if errors.Is(err, repository.ErrAgentPlanNotFound) {
			return nil, werrors.NewNotFoundError("已批准的计划不存在")
		}
		return nil, err
	}
	if plan == nil {
		return nil, werrors.NewNotFoundError("已批准的计划不存在")
	}
	if plan.SessionID != sessionID {
		return nil, werrors.NewValidationError("计划不属于当前会话")
	}
	switch plan.Status {
	case types.AgentPlanStatusApproved, types.AgentPlanStatusExecuting, types.AgentPlanStatusPaused:
	default:
		return nil, werrors.NewValidationError("计划不可执行")
	}
	content, err := s.home.ReadPlan(plan.WorkspaceID, plan.SessionID, plan.ID)
	if err != nil {
		return nil, err
	}
	if plan.Status != types.AgentPlanStatusExecuting {
		plan.Status = types.AgentPlanStatusExecuting
		if err := s.plans.Save(ctx, plan); err != nil {
			return nil, err
		}
	}
	return s.view(ctx, plan, content)
}

func (s *agentPlanService) load(ctx context.Context, id string) (*types.AgentPlan, string, error) {
	tenantID, userID, err := planTenantUser(ctx)
	if err != nil {
		return nil, "", err
	}
	plan, err := s.plans.Get(ctx, tenantID, userID, id)
	if err != nil {
		if errors.Is(err, repository.ErrAgentPlanNotFound) {
			return nil, "", werrors.NewNotFoundError("计划不存在")
		}
		return nil, "", err
	}
	if plan == nil {
		return nil, "", werrors.NewNotFoundError("计划不存在")
	}
	content, err := s.home.ReadPlan(plan.WorkspaceID, plan.SessionID, plan.ID)
	if err != nil {
		return nil, "", err
	}
	return plan, content, nil
}

func (s *agentPlanService) view(
	ctx context.Context, plan *types.AgentPlan, content string,
) (*types.AgentPlanView, error) {
	steps := parsePlanSteps(content)
	if len(steps) == 0 {
		steps = plan.StepState
	} else {
		for index := range steps {
			if index >= len(plan.StepState) || steps[index].Status == types.AgentPlanStepDone {
				continue
			}
			if stored := plan.StepState[index].Status; stored != "" && stored != types.AgentPlanStepDone {
				steps[index].Status = stored
			}
		}
	}
	view := &types.AgentPlanView{
		ID: plan.ID, SessionID: plan.SessionID, MessageID: plan.MessageID,
		Title: plan.Title, Status: plan.Status, Steps: steps,
		BaseDocuments: plan.BaseDocuments, Revision: plan.Revision,
		ExecutionMode: plan.ExecutionMode, Content: content,
		ReadOnly:   plan.Status != types.AgentPlanStatusDraft,
		ApprovedAt: plan.ApprovedAt, ExecutedAt: plan.ExecutedAt,
		CreatedAt: plan.CreatedAt, UpdatedAt: plan.UpdatedAt,
	}
	view.StaleDocuments = s.staleDocuments(ctx, plan)
	return view, nil
}

func (s *agentPlanService) staleDocuments(ctx context.Context, plan *types.AgentPlan) []types.AgentPlanDocument {
	if plan == nil || len(plan.BaseDocuments) == 0 || s.docVersions == nil {
		return nil
	}
	stale := make([]types.AgentPlanDocument, 0)
	for _, doc := range plan.BaseDocuments {
		latest, err := s.docVersions.LatestVersion(ctx, plan.TenantID, doc.KnowledgeID)
		if err != nil || latest == nil {
			continue
		}
		if latest.ID != doc.VersionID {
			stale = append(stale, doc)
		}
	}
	return stale
}

func (s *agentPlanService) baseDocuments(
	ctx context.Context, tenantID uint64, scope types.AgentWorkspaceScope,
) types.AgentPlanDocumentList {
	if len(scope.KnowledgeIDs) == 0 {
		return nil
	}
	docs := make([]types.AgentPlanDocument, 0, len(scope.KnowledgeIDs))
	for _, id := range scope.KnowledgeIDs {
		latest, err := s.docVersions.LatestVersion(ctx, tenantID, id)
		if err != nil || latest == nil {
			continue
		}
		docs = append(docs, types.AgentPlanDocument{KnowledgeID: id, VersionID: latest.ID})
	}
	return docs
}

func planCaller(ctx context.Context, fallback string) string {
	if userID, ok := types.UserIDFromContext(ctx); ok && strings.TrimSpace(userID) != "" {
		return userID
	}
	return strings.TrimSpace(fallback)
}

func planTenantUser(ctx context.Context) (uint64, string, error) {
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return 0, "", err
	}
	userID, _ := types.UserIDFromContext(ctx)
	return tenantID, strings.TrimSpace(userID), nil
}
