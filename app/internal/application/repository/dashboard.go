package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// dashboardRepository backs the personal board (landing page). It reads narrow
// column sets inside a half-open window and lets the service bucket them by the
// owner's local day, so the SQL stays identical across PostgreSQL and SQLite.
type dashboardRepository struct{ db *gorm.DB }

func NewDashboardRepository(db *gorm.DB) interfaces.DashboardRepository {
	return &dashboardRepository{db: db}
}

func (r *dashboardRepository) ListReviewLogs(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReviewLogRow, error) {
	var rows []*types.ReviewLogRow
	err := r.db.WithContext(ctx).Table("review_logs").
		Select("reviewed_at, rating").
		Where("tenant_id = ? AND reviewed_at >= ? AND reviewed_at < ?", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListReviewSessions(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReviewSessionRow, error) {
	var rows []*types.ReviewSessionRow
	err := r.db.WithContext(ctx).Table("review_sessions").
		Select("created_at, id, mode, status, planned_count, completed_count").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ?", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListReviewCards(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReviewCardRow, error) {
	var rows []*types.ReviewCardRow
	err := r.db.WithContext(ctx).Table("review_cards").
		Select("created_at, id, question, group_id").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ?", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListReadingRuns(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReadingRunRow, error) {
	var rows []*types.ReadingRunRow
	// The run itself has no title column; the originating session carries the
	// human-readable name shown in the board's day detail.
	err := r.db.WithContext(ctx).Table("reading_runs AS r").
		Select("r.created_at AS created_at, r.id AS id, r.session_id AS session_id, COALESCE(s.title, '') AS title, r.status AS status, r.step_count AS step_count").
		Joins("LEFT JOIN sessions s ON s.id = r.session_id").
		Where("r.tenant_id = ? AND r.created_at >= ? AND r.created_at < ?", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListKnowledge(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.KnowledgeRow, error) {
	var rows []*types.KnowledgeRow
	err := r.db.WithContext(ctx).Table("knowledges").
		Select("created_at, id, title, parse_status, knowledge_base_id").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListChunks(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ChunkRow, error) {
	var rows []*types.ChunkRow
	err := r.db.WithContext(ctx).Table("chunks").
		Select("created_at").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListSessions(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.SessionRow, error) {
	var rows []*types.SessionRow
	err := r.db.WithContext(ctx).Table("sessions").
		Select("created_at, id, title, surface, workspace_id").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

// ListMessages joins sessions because messages carries no tenant column; the
// session row is the tenant anchor.
func (r *dashboardRepository) ListMessages(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.MessageRow, error) {
	var rows []*types.MessageRow
	err := r.db.WithContext(ctx).Table("messages AS m").
		Select("m.created_at AS created_at, m.role AS role, m.knowledge_references AS refs, m.session_id AS session_id, s.title AS title, s.surface AS surface").
		Joins("JOIN sessions s ON s.id = m.session_id").
		Where("s.tenant_id = ? AND m.created_at >= ? AND m.created_at < ? AND m.deleted_at IS NULL", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListAgentWorkspaces(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.AgentWorkspaceRow, error) {
	var rows []*types.AgentWorkspaceRow
	err := r.db.WithContext(ctx).Table("agent_workspaces").
		Select("created_at, id, title").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ?", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}
