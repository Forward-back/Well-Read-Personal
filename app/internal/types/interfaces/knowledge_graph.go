package interfaces

import (
	"context"

	"gaze/internal/types"
)

// KnowledgeGraphRepository persists graph nodes and edges. App is the sole
// owner of graph state; RAG only receives card and content documents.
type KnowledgeGraphRepository interface {
	CreateNode(ctx context.Context, node *types.KnowledgeNode) error
	GetNode(ctx context.Context, id string) (*types.KnowledgeNode, error)
	ListNodesByIDs(ctx context.Context, tenantID uint64, ids []string) ([]*types.KnowledgeNode, error)
	ListNodesByKnowledgeBase(ctx context.Context, tenantID uint64, kbID string, nodeType string) ([]*types.KnowledgeNode, error)
	ListNodesByKnowledgeIDs(ctx context.Context, tenantID uint64, knowledgeIDs []string) ([]*types.KnowledgeNode, error)
	ReplaceNodes(ctx context.Context, tenantID uint64, kbID string, knowledgeIDs []string, nodes []*types.KnowledgeNode) error
	DeleteByKnowledge(ctx context.Context, tenantID uint64, knowledgeID string) ([]string, error)
	DeleteByKnowledgeBase(ctx context.Context, tenantID uint64, kbID string) error

	ListEdgesFrom(ctx context.Context, tenantID uint64, nodeIDs []string, edgeTypes []string) ([]*types.KnowledgeEdge, error)
	ListEdgesTo(ctx context.Context, tenantID uint64, nodeIDs []string, edgeTypes []string) ([]*types.KnowledgeEdge, error)
	ReplaceEdgesFrom(ctx context.Context, tenantID uint64, fromNodeIDs []string, edges []*types.KnowledgeEdge) error
	UpsertEdges(ctx context.Context, edges []*types.KnowledgeEdge) error

	UpdateCardSync(ctx context.Context, id, status, errMsg string) error
	CountIncoming(ctx context.Context, tenantID uint64, toNodeID, edgeType string) (int64, error)
}

// KnowledgeGraphRecallService performs card coarse recall and one-hop graph
// expansion for both session QA and Agent knowledge_search.
type KnowledgeGraphRecallService interface {
	Prepare(ctx context.Context, scope types.GraphRecallScope, queries []string, maxCandidates int) (*types.GraphRecallPlan, error)
}
