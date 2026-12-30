package repository

import (
	"context"
	"strings"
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
		Select("created_at, knowledge_id").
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

// ListReviewLogDetails answers "which cards did I grade today". review_logs carries
// card_id, so the question text comes from the card it belongs to.
func (r *dashboardRepository) ListReviewLogDetails(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReviewLogDetailRow, error) {
	var rows []*types.ReviewLogDetailRow
	err := r.db.WithContext(ctx).Table("review_logs AS l").
		Select("l.reviewed_at AS reviewed_at, l.rating AS rating, l.card_id AS card_id, COALESCE(c.question, '') AS question, COALESCE(c.group_id, '') AS group_id").
		Joins("LEFT JOIN review_cards c ON c.id = l.card_id").
		Where("l.tenant_id = ? AND l.reviewed_at >= ? AND l.reviewed_at < ?", tenantID, from, to).
		Order("l.reviewed_at ASC").
		Find(&rows).Error
	return rows, err
}

// ListMessageDetails reads the questions asked that day. Only user rows are
// returned: the drawer shows what was asked, not every answer.
func (r *dashboardRepository) ListMessageDetails(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.MessageDetailRow, error) {
	var rows []*types.MessageDetailRow
	err := r.db.WithContext(ctx).Table("messages AS m").
		Select("m.id AS id, m.created_at AS created_at, m.session_id AS session_id, m.content AS content").
		Joins("JOIN sessions s ON s.id = m.session_id").
		Where("s.tenant_id = ? AND m.role = ? AND m.created_at >= ? AND m.created_at < ? AND m.deleted_at IS NULL", tenantID, "user", from, to).
		Order("m.created_at ASC").
		Find(&rows).Error
	return rows, err
}

// ListKnowledgeDetails adds the parse error the calendar window leaves out.
func (r *dashboardRepository) ListKnowledgeDetails(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.KnowledgeDetailRow, error) {
	var rows []*types.KnowledgeDetailRow
	err := r.db.WithContext(ctx).Table("knowledges").
		Select("created_at, id, title, parse_status, error_message, knowledge_base_id").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL", tenantID, from, to).
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}

// ListReadingSteps reconstructs which sections a day worked. reading_run_steps has
// no tenant column, so the run row is the tenant anchor.
func (r *dashboardRepository) ListReadingSteps(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReadingStepRow, error) {
	var rows []*types.ReadingStepRow
	err := r.db.WithContext(ctx).Table("reading_run_steps AS s").
		Select("s.run_id AS run_id, s.section_id AS section_id, s.action AS action, s.created_at AS created_at, COALESCE(sess.title, '') AS run_title, r.status AS run_status, r.session_id AS run_session_id").
		Joins("JOIN reading_runs r ON r.id = s.run_id").
		Joins("LEFT JOIN sessions sess ON sess.id = r.session_id").
		Where("r.tenant_id = ? AND s.created_at >= ? AND s.created_at < ?", tenantID, from, to).
		Order("s.created_at ASC").
		Find(&rows).Error
	return rows, err
}

// readingNoteTables maps a note kind to its table. Every table carries run_id,
// tenant_id and created_at, so one UNION ALL gives the day's counts in a single
// round trip and stays dialect-neutral (COUNT + GROUP BY only).
var readingNoteTables = []struct{ kind, table string }{
	{"questions", "reading_questions"},
	{"conclusions", "reading_conclusions"},
	{"terms", "reading_terms"},
	{"contradictions", "reading_contradictions"},
	{"self_tests", "reading_self_tests"},
	{"feynman", "reading_feynman_attempts"},
	{"annotations", "reading_annotations"},
}

func (r *dashboardRepository) ListReadingNoteCounts(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReadingNoteRow, error) {
	parts := make([]string, 0, len(readingNoteTables))
	args := make([]any, 0, len(readingNoteTables)*3)
	for _, entry := range readingNoteTables {
		parts = append(parts, "SELECT run_id AS run_id, ? AS kind, COUNT(*) AS count FROM "+entry.table+
			" WHERE tenant_id = ? AND created_at >= ? AND created_at < ? GROUP BY run_id")
		args = append(args, entry.kind, tenantID, from, to)
	}
	var rows []*types.ReadingNoteRow
	err := r.db.WithContext(ctx).Raw(strings.Join(parts, " UNION ALL "), args...).Scan(&rows).Error
	return rows, err
}

// ListReadingAnnotations returns the highlights left that day. They are the only
// reading note that can be deep-linked (knowledge_id + chunk_id address a chunk).
func (r *dashboardRepository) ListReadingAnnotations(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReadingAnnotationRow, error) {
	var rows []*types.ReadingAnnotationRow
	err := r.db.WithContext(ctx).Table("reading_annotations").
		Select("id, run_id, quote, comment, knowledge_id, chunk_id, created_at").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ? AND status <> ?", tenantID, from, to, "deleted").
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListSkillUsages(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.SkillUsageRow, error) {
	var rows []*types.SkillUsageRow
	// agent_skill_usages stores skill_id only; the display name lives in the skill
	// catalog. COALESCE keeps the id visible if a catalog row was deleted.
	err := r.db.WithContext(ctx).Table("agent_skill_usages AS u").
		Select("COALESCE(NULLIF(c.name, ''), u.skill_id) AS skill_name, u.session_id AS session_id, u.created_at AS created_at").
		Joins("LEFT JOIN tenant_skill_catalog c ON c.id = u.skill_id").
		Where("u.tenant_id = ? AND u.created_at >= ? AND u.created_at < ?", tenantID, from, to).
		Order("u.created_at ASC").
		Find(&rows).Error
	return rows, err
}
