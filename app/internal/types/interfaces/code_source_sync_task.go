package interfaces

import (
	"context"
	"time"

	"gaze/internal/types"
)

// CodeSourceSyncTaskRepository persists async code-source sync tasks. State
// lives in the database (not Redis) so Lite mode exposes the same progress.
type CodeSourceSyncTaskRepository interface {
	Create(ctx context.Context, task *types.CodeSourceSyncTask) error
	GetByID(ctx context.Context, tenantID uint64, id string) (*types.CodeSourceSyncTask, error)
	FindActive(ctx context.Context, tenantID uint64, kbID, sourceKey string) (*types.CodeSourceSyncTask, error)
	GetLatestForKB(ctx context.Context, tenantID uint64, kbID string) (*types.CodeSourceSyncTask, error)
	Update(ctx context.Context, task *types.CodeSourceSyncTask) error
	// TouchHeartbeat refreshes only the heartbeat column so a long stage can
	// hold its lease without rewriting the whole row.
	TouchHeartbeat(ctx context.Context, id string, at time.Time) error
}
