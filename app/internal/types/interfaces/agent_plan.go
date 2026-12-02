package interfaces

import (
	"context"

	"gaze/internal/types"
)

// AgentPlanRepository indexes plan documents stored under .gaze/plans. The
// Markdown body is file-authoritative; rows carry status and step state.
type AgentPlanRepository interface {
	Create(ctx context.Context, plan *types.AgentPlan) error
	Get(ctx context.Context, tenantID uint64, userID, id string) (*types.AgentPlan, error)
	GetActiveDraft(ctx context.Context, tenantID uint64, userID, sessionID string) (*types.AgentPlan, error)
	GetLatestExecutable(ctx context.Context, tenantID uint64, userID, sessionID string) (*types.AgentPlan, error)
	ListBySession(ctx context.Context, tenantID uint64, userID, sessionID string) ([]*types.AgentPlan, error)
	Save(ctx context.Context, plan *types.AgentPlan) error
	SetPausedBySession(ctx context.Context, tenantID uint64, userID, sessionID string) (int64, error)
	DeleteBySession(ctx context.Context, tenantID uint64, userID, sessionID string) (int64, error)
}
