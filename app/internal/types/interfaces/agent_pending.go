package interfaces

import (
	"context"
	"time"

	"gaze/internal/types"
)

// AgentPendingRepository persists L2/L3 dry-run tasks and document lineage.
type AgentPendingRepository interface {
	Create(ctx context.Context, task *types.AgentPendingTask) error
	Get(ctx context.Context, tenantID uint64, id string) (*types.AgentPendingTask, error)
	Save(ctx context.Context, task *types.AgentPendingTask) error
	CreateLineage(ctx context.Context, rows []*types.DocLineage) error
	ListLineageByDestination(ctx context.Context, tenantID uint64, knowledgeID string) ([]*types.DocLineage, error)
	// ListExpired returns pending tasks past their expires_at.
	ListExpired(ctx context.Context, before time.Time, limit int) ([]*types.AgentPendingTask, error)
	// ListOpenBySession returns still-pending tasks for one session. The Agent
	// uses it to aggregate L1 edits per document and to block new writes while
	// a document already has an open confirmation card.
	ListOpenBySession(ctx context.Context, tenantID uint64, sessionID string) ([]*types.AgentPendingTask, error)
	// ListBySession returns every pending task for one session (all statuses),
	// ordered oldest first, so the workspace can render historical cards and
	// normalize expired pending tasks on read.
	ListBySession(ctx context.Context, tenantID uint64, sessionID string) ([]*types.AgentPendingTask, error)
	// ExpireIfPending transitions a still-pending task to expired atomically,
	// returning whether this call performed the transition.
	ExpireIfPending(ctx context.Context, tenantID uint64, id string, now time.Time) (bool, error)
	// ListOpenByTenant returns pending, unexpired tasks for reconciliation.
	ListOpenByTenant(ctx context.Context, tenantID uint64) ([]*types.AgentPendingTask, error)
	// FailOpenByKnowledge marks still-pending tasks targeting any of the given
	// documents as failed, used when those documents are permanently purged.
	FailOpenByKnowledge(ctx context.Context, tenantID uint64, knowledgeIDs []string, errMsg string, now time.Time) (int64, error)
	// DeleteLineageByKnowledge removes split/merge provenance rows that point
	// at permanently deleted documents.
	DeleteLineageByKnowledge(ctx context.Context, tenantID uint64, knowledgeIDs []string) error
}

// AgentPendingService plans and executes confirmed structural changes.
type AgentPendingService interface {
	Plan(ctx context.Context, req *types.AgentPendingPlanRequest) (*types.AgentPendingTask, error)
	Get(ctx context.Context, id string) (*types.AgentPendingView, error)
	ListBySession(ctx context.Context, sessionID string) ([]*types.AgentPendingView, error)
	Confirm(ctx context.Context, id string, req *types.AgentConfirmRequest) (*types.AgentPendingExecuteResult, error)
	Reject(ctx context.Context, id string, req *types.AgentConfirmRequest) (*types.AgentPendingView, error)
	PurgeExpired(ctx context.Context, before time.Time) (int, error)
}
