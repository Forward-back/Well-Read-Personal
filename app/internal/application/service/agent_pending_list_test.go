package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gaze/internal/application/repository"
	"gaze/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openPendingTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "pending.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.Exec(`CREATE TABLE agent_pending_tasks (
		id TEXT PRIMARY KEY, tenant_id INTEGER, user_id TEXT, session_id TEXT, message_id TEXT, tool_call_id TEXT,
		tool_name TEXT NOT NULL, risk_level TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending',
		target_knowledge_ids TEXT, dry_run TEXT, base_version_id TEXT, token_hash TEXT, token_expires_at DATETIME,
		token_consumed_at DATETIME, confirm_comment TEXT, applied_version_ids TEXT,
		resolve_draft_knowledge_id TEXT NOT NULL DEFAULT '', plan_id TEXT NOT NULL DEFAULT '',
		plan_step_indexes TEXT NOT NULL DEFAULT '[]', error TEXT, expires_at DATETIME,
		created_at DATETIME, updated_at DATETIME
	)`).Error)
	return db
}

func TestListBySessionNormalizesExpiredPendingTasks(t *testing.T) {
	db := openPendingTestDB(t)

	now := time.Now()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	rows := []*types.AgentPendingTask{
		{ID: "expired", TenantID: 7, SessionID: "s1", ToolName: "overwrite_document", RiskLevel: "L3",
			Status: types.AgentPendingStatusPending, ExpiresAt: past, CreatedAt: past},
		{ID: "future", TenantID: 7, SessionID: "s1", ToolName: "overwrite_document", RiskLevel: "L3",
			Status: types.AgentPendingStatusPending, ExpiresAt: future, CreatedAt: now},
		{ID: "applied", TenantID: 7, SessionID: "s1", ToolName: "overwrite_document", RiskLevel: "L3",
			Status: types.AgentPendingStatusApplied, ExpiresAt: future, CreatedAt: now},
		{ID: "other-expired", TenantID: 7, SessionID: "s2", ToolName: "overwrite_document", RiskLevel: "L3",
			Status: types.AgentPendingStatusPending, ExpiresAt: past, CreatedAt: past},
	}
	require.NoError(t, db.Create(&rows).Error)
	svc := &agentPendingService{pendingRepo: repository.NewAgentPendingRepository(db)}
	ctx := types.WithExecutionTenant(context.Background(), 7)

	views, err := svc.ListBySession(ctx, "s1")
	require.NoError(t, err)
	require.Len(t, views, 3)
	byID := map[string]*types.AgentPendingView{}
	for _, view := range views {
		byID[view.ID] = view
	}
	require.Equal(t, types.AgentPendingStatusExpired, byID["expired"].Status)
	require.Equal(t, types.AgentPendingStatusPending, byID["future"].Status)
	require.Equal(t, types.AgentPendingStatusApplied, byID["applied"].Status)

	var expiredRow, otherRow types.AgentPendingTask
	require.NoError(t, db.Where("id = ?", "expired").First(&expiredRow).Error)
	require.Equal(t, types.AgentPendingStatusExpired, expiredRow.Status)
	require.NoError(t, db.Where("id = ?", "other-expired").First(&otherRow).Error)
	require.Equal(t, types.AgentPendingStatusPending, otherRow.Status)

	// Repeated reads are idempotent; Get also normalizes on read.
	again, err := svc.ListBySession(ctx, "s1")
	require.NoError(t, err)
	require.Len(t, again, 3)
	got, err := svc.Get(ctx, "expired")
	require.NoError(t, err)
	require.Equal(t, types.AgentPendingStatusExpired, got.Status)
}

func TestExpirePendingTaskNoOpForFutureOrTerminal(t *testing.T) {
	db := openPendingTestDB(t)
	svc := &agentPendingService{pendingRepo: repository.NewAgentPendingRepository(db)}
	future := &types.AgentPendingTask{ID: "future", TenantID: 7, Status: types.AgentPendingStatusPending, ExpiresAt: time.Now().Add(time.Hour)}
	done := &types.AgentPendingTask{ID: "done", TenantID: 7, Status: types.AgentPendingStatusApplied, ExpiresAt: time.Now().Add(-time.Hour)}
	require.NoError(t, db.Create(&[]*types.AgentPendingTask{future, done}).Error)
	require.False(t, svc.expirePendingTask(context.Background(), 7, future, time.Now()))
	require.False(t, svc.expirePendingTask(context.Background(), 7, done, time.Now()))
}
