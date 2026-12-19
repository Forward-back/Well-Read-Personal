package service

import (
	"context"
	"fmt"

	"gaze/internal/types"
)

// syncMovedKnowledgeGraph fixes graph state after a move that keeps the
// knowledge row and its chunks (reuse_vectors): the source KB must not keep
// exposing nodes or card documents for a document it no longer owns, and the
// target KB rebuilds the document graph (and card pushes) from the moved
// chunks. Code files and FAQ entries have no document graph; their stale rows
// are only removed. A target KB with graph disabled is not rebuilt; the daily
// backfill rebuilds it once the graph is enabled there.
func (s *knowledgeService) syncMovedKnowledgeGraph(
	ctx context.Context, knowledge *types.Knowledge, targetKB *types.KnowledgeBase,
) error {
	if knowledge == nil || targetKB == nil {
		return nil
	}
	if knowledge.KnowledgeBaseID != targetKB.ID {
		return fmt.Errorf("moved knowledge %s is not in target knowledge base %s", knowledge.ID, targetKB.ID)
	}
	s.deleteKnowledgeGraph(ctx, knowledge.TenantID, knowledge.ID)
	if !targetKB.GraphEnabled || knowledge.Type == types.KnowledgeTypeCode || knowledge.Type == types.KnowledgeTypeFAQ {
		return nil
	}
	if s.docVersions == nil {
		return nil
	}
	if err := s.docVersions.RebuildDocumentGraph(ctx, knowledge.TenantID, targetKB.ID, knowledge.ID); err != nil {
		return fmt.Errorf("rebuild moved knowledge graph %s: %w", knowledge.ID, err)
	}
	return nil
}
