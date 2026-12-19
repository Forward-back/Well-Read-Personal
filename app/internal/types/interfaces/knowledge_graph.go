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
	// ReplaceGraph atomically replaces the graph rows for the supplied knowledge
	// rows: outgoing edges of the old and new node sets plus the old nodes are
	// dropped, then the new nodes and edges are inserted in one transaction so
	// a crash can never leave nodes without their edges.
	ReplaceGraph(ctx context.Context, tenantID uint64, kbID string, knowledgeIDs []string, nodes []*types.KnowledgeNode, edges []*types.KnowledgeEdge) error
	DeleteByKnowledge(ctx context.Context, tenantID uint64, knowledgeID string) ([]string, error)
	DeleteByKnowledgeBase(ctx context.Context, tenantID uint64, kbID string) error

	ListEdgesFrom(ctx context.Context, tenantID uint64, nodeIDs []string, edgeTypes []string) ([]*types.KnowledgeEdge, error)
	ListEdgesTo(ctx context.Context, tenantID uint64, nodeIDs []string, edgeTypes []string) ([]*types.KnowledgeEdge, error)
	UpsertEdges(ctx context.Context, edges []*types.KnowledgeEdge) error

	UpdateCardSync(ctx context.Context, id, status, errMsg string) error
	CountIncoming(ctx context.Context, tenantID uint64, toNodeID, edgeType string) (int64, error)

	// ListGraphNodes returns graph nodes for one knowledge base joined with
	// their live knowledge rows (deleted knowledge rows are excluded while
	// nodes without a knowledge row stay visible).
	ListGraphNodes(ctx context.Context, tenantID uint64, kbID string, nodeTypes []string, folderPath string) ([]*types.KnowledgeGraphNodeRow, error)
	// GetGraphNodeDetail returns one joined node row within the KB, or nil.
	GetGraphNodeDetail(ctx context.Context, tenantID uint64, kbID, nodeID string) (*types.KnowledgeGraphNodeRow, error)
	// ListEdgesByKnowledgeBase returns all edges of one knowledge base.
	ListEdgesByKnowledgeBase(ctx context.Context, tenantID uint64, kbID string) ([]*types.KnowledgeEdge, error)
	// CountKnowledgeParseStatuses counts pending/processing/finalizing and
	// failed non-deleted knowledge rows in one knowledge base.
	CountKnowledgeParseStatuses(ctx context.Context, tenantID uint64, kbID string) (pending int64, failed int64, err error)
}

// KnowledgeGraphRecallService performs card coarse recall and one-hop graph
// expansion for both session QA and Agent knowledge_search.
type KnowledgeGraphRecallService interface {
	Prepare(ctx context.Context, scope types.GraphRecallScope, queries []string, maxCandidates int) (*types.GraphRecallPlan, error)
}
