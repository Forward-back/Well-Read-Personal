package interfaces

import (
	"context"

	"gaze/internal/types"
)

// AgentSettingsService owns the owner-scoped Agent-workspace personalisation:
// identity fields, reply-style prompts and the layered system prompt builder.
type AgentSettingsService interface {
	// Get returns the owner's settings view, falling back to defaults when no
	// row exists.
	Get(ctx context.Context, tenantID uint64, userID string) (*types.AgentSettingsView, error)
	// Update replaces the identity/instruction fields; reply-style overrides
	// are managed through SetStylePrompt/ResetStylePrompt.
	Update(ctx context.Context, tenantID uint64, userID string, req *types.UpdateAgentSettingsRequest) (*types.AgentSettingsView, error)
	// SetStylePrompt stores the owner's override for one built-in style.
	SetStylePrompt(ctx context.Context, tenantID uint64, userID, style, prompt string) (*types.AgentSettingsView, error)
	// ResetStylePrompt drops one style override.
	ResetStylePrompt(ctx context.Context, tenantID uint64, userID, style string) (*types.AgentSettingsView, error)
	// Reset removes the owner's row, restoring every default.
	Reset(ctx context.Context, tenantID uint64, userID string) (*types.AgentSettingsView, error)
	// BuildAgentSystemPrompt renders the layered Agent-workspace system prompt
	// for the owner's next turn.
	BuildAgentSystemPrompt(ctx context.Context, tenantID uint64, userID string) (string, error)
}
