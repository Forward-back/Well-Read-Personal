package service

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/hibiken/asynq"

	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// buildQuestionGenerationBatches turns the document's text chunks into batched
// question-generation payloads. Boundary ids give each batch neighbour context,
// mirroring the post-process fan-out used during ingestion.
func buildQuestionGenerationBatches(
	tenantID uint64,
	knowledgeBaseID string,
	knowledgeID string,
	questionCount int,
	chunks []*types.Chunk,
) []types.QuestionGenerationPayload {
	text := make([]*types.Chunk, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk == nil || chunk.ChunkType != types.ChunkTypeText || !chunk.IsEnabled {
			continue
		}
		if strings.TrimSpace(chunk.Content) == "" {
			continue
		}
		text = append(text, chunk)
	}
	sort.Slice(text, func(i, j int) bool { return text[i].ChunkIndex < text[j].ChunkIndex })
	if questionCount <= 0 {
		questionCount = 3
	}
	if questionCount > 10 {
		questionCount = 10
	}

	var payloads []types.QuestionGenerationPayload
	batchIndex := 0
	for start := 0; start < len(text); start += questionGenChunkBatchSize {
		end := start + questionGenChunkBatchSize
		if end > len(text) {
			end = len(text)
		}
		batch := text[start:end]
		chunkIDs := make([]string, len(batch))
		for i, chunk := range batch {
			chunkIDs[i] = chunk.ID
		}
		payload := types.QuestionGenerationPayload{
			TenantID:        tenantID,
			KnowledgeBaseID: knowledgeBaseID,
			KnowledgeID:     knowledgeID,
			QuestionCount:   questionCount,
			ChunkIDs:        chunkIDs,
			BatchIndex:      batchIndex,
		}
		if start > 0 {
			payload.PrevChunkID = text[start-1].ID
		}
		if end < len(text) {
			payload.NextChunkID = text[end].ID
		}
		payloads = append(payloads, payload)
		batchIndex++
	}
	return payloads
}

// enqueueQuestionRegenerationAfterEdit re-runs question generation for the
// freshly rebuilt chunks of a document after a full-text edit: chunk rebuilds
// allocate new IDs, so auxiliary recall questions would otherwise be lost
// silently. No-op unless the knowledge base enables question generation.
func (s *knowledgeService) enqueueQuestionRegenerationAfterEdit(
	ctx context.Context, kb *types.KnowledgeBase, knowledge *types.Knowledge,
) {
	if s == nil {
		return
	}
	enqueueQuestionRegeneration(ctx, s.chunkRepo, s.task, kb, knowledge)
}

func enqueueQuestionRegeneration(
	ctx context.Context,
	chunkRepo interfaces.ChunkRepository,
	task interfaces.TaskEnqueuer,
	kb *types.KnowledgeBase,
	knowledge *types.Knowledge,
) {
	if chunkRepo == nil || task == nil || kb == nil || knowledge == nil {
		return
	}
	qg := kb.QuestionGenerationConfig
	if qg == nil || !qg.Enabled {
		return
	}
	chunks, err := chunkRepo.ListChunksByKnowledgeID(ctx, knowledge.TenantID, knowledge.ID)
	if err != nil {
		logger.Warnf(ctx, "[QuestionRegen] list chunks for %s failed: %v", knowledge.ID, err)
		return
	}
	payloads := buildQuestionGenerationBatches(
		knowledge.TenantID, knowledge.KnowledgeBaseID, knowledge.ID, qg.QuestionCount, chunks,
	)
	enqueued := 0
	for _, payload := range payloads {
		raw, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		job := asynq.NewTask(types.TypeQuestionGeneration, raw,
			asynq.Queue(types.QueueQuestion), asynq.MaxRetry(3), asynq.Timeout(30*time.Minute))
		if _, err := task.Enqueue(job); err != nil {
			logger.Warnf(ctx, "[QuestionRegen] enqueue batch %d for %s failed: %v",
				payload.BatchIndex, knowledge.ID, err)
			continue
		}
		enqueued++
	}
	if len(payloads) > 0 {
		logger.Infof(ctx, "[QuestionRegen] enqueued %d/%d question batches for %s after full-text edit",
			enqueued, len(payloads), knowledge.ID)
	}
}
