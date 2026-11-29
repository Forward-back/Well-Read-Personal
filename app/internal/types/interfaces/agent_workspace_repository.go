package interfaces

import (
	"context"

	"gaze/internal/types"
)

// AgentWorkspaceRepository stores Agent workspaces (owner-scoped KB groups).
type AgentWorkspaceRepository interface {
	Create(ctx context.Context, workspace *types.AgentWorkspace) error
	Get(ctx context.Context, tenantID uint64, userID, id string) (*types.AgentWorkspace, error)
	List(ctx context.Context, tenantID uint64, userID string) ([]*types.AgentWorkspace, error)
	Update(ctx context.Context, tenantID uint64, userID, id, title string, kbIDs, knowledgeIDs []string) (int64, error)
	// DeleteCascade removes the workspace and its sessions/messages/pending
	// tasks. Documents and their versions are never deleted here.
	DeleteCascade(ctx context.Context, tenantID uint64, userID, id string) error
}
