package interfaces

import (
	"context"

	"gaze/internal/types"
)

// AgentPlanService owns plan documents under .gaze/plans and their index.
type AgentPlanService interface {
	Submit(ctx context.Context, scope types.AgentWorkspaceScope, turn types.AgentWorkspaceTurnContext, req *types.SubmitPlanRequest) (*types.AgentPlanView, error)
	Get(ctx context.Context, id string) (*types.AgentPlanView, error)
	ListBySession(ctx context.Context, sessionID string) ([]*types.AgentPlanView, error)
	UpdateContent(ctx context.Context, id string, content string) (*types.AgentPlanView, error)
	SaveRevision(ctx context.Context, id string) (*types.AgentPlanView, error)
	Approve(ctx context.Context, id string, req *types.ApproveAgentPlanRequest) (*types.AgentPlanView, error)
	Reject(ctx context.Context, id string) (*types.AgentPlanView, error)
	UpdateProgress(ctx context.Context, id string, req *types.UpdatePlanProgressRequest) (*types.AgentPlanView, error)
	PauseBySession(ctx context.Context, sessionID string) (int64, error)
	DeleteBySession(ctx context.Context, sessionID string) error
	GetForExecution(ctx context.Context, sessionID, planID string) (*types.AgentPlanView, error)
}
