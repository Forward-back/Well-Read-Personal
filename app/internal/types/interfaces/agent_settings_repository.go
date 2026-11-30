package interfaces

import (
	"context"

	"gaze/internal/types"
)

// AgentSettingsRepository stores one Agent-workspace settings row per owner.
type AgentSettingsRepository interface {
	// Get returns the owner's settings or nil when no row exists yet.
	Get(ctx context.Context, userID string) (*types.AgentSettings, error)
	// Upsert inserts or replaces the owner's settings row.
	Upsert(ctx context.Context, settings *types.AgentSettings) error
	// Delete removes the owner's settings row, restoring defaults.
	Delete(ctx context.Context, userID string) error
}
