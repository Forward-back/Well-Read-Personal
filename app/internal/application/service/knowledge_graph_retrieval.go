package service

import (
	"context"

	"gaze/internal/engine"
	"gaze/internal/logger"
	"gaze/internal/types"
)

// buildGraphChatOptions delegates card coarse recall and graph expansion to the
// shared recall service so session QA and Agent knowledge_search cannot drift.
func (s *sessionService) buildGraphChatOptions(
	ctx context.Context, kbIDs []string, question string,
) (engine.ChatOptions, bool) {
	if s.graphRecall == nil || len(kbIDs) == 0 {
		return engine.ChatOptions{}, false
	}
	tenantID, _ := types.TenantIDFromContext(ctx)
	plan, err := s.graphRecall.Prepare(ctx, types.GraphRecallScope{
		TenantID:         tenantID,
		KnowledgeBaseIDs: kbIDs,
	}, []string{question}, 8)
	if err != nil || plan == nil || plan.Degraded != "" || len(plan.DocumentIDs) == 0 {
		reason := "empty_plan"
		if plan != nil && plan.Degraded != "" {
			reason = plan.Degraded
		}
		logger.Infof(ctx, "[graph-recall] degraded: %s (err=%v)", reason, err)
		return engine.ChatOptions{}, false
	}
	// Narrowing document_ids while searching the full KB set would silently
	// drop KBs the plan did not cover (e.g. graph disabled or no card hits).
	if !plan.CoversKnowledgeBases(kbIDs) {
		logger.Infof(ctx, "[graph-recall] degraded: kb_coverage_mismatch")
		return engine.ChatOptions{}, false
	}
	blocks := make([]engine.ContextBlock, 0, len(plan.ContextBlocks))
	for _, block := range plan.ContextBlocks {
		blocks = append(blocks, engine.ContextBlock{
			Kind:   block.Kind,
			NodeID: block.NodeID,
			Text:   block.Text,
		})
	}
	return engine.ChatOptions{
		DocumentIDs:   plan.DocumentIDs,
		DocumentKinds: plan.DocumentKinds,
		ContextBlocks: blocks,
	}, true
}
