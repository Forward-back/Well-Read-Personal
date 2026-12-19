package interfaces

import (
	"context"

	"gaze/internal/types"
)

// KnowledgeGraphViewService serves the read-only relationship graph pages.
// It never writes graph state.
type KnowledgeGraphViewService interface {
	GetGlobalGraph(ctx context.Context, kb *types.KnowledgeBase, query types.KnowledgeGraphQuery) (*types.KnowledgeGraphView, error)
	GetLocalGraph(ctx context.Context, kb *types.KnowledgeBase, nodeID string, depth int) (*types.KnowledgeGraphLocalView, error)
}
