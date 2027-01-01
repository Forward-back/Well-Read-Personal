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

// utcWindow keeps the half-open window's instant but hands the drivers UTC
// boundaries. SQLite stores these datetime columns as text and compares them by
// byte order without parsing offsets, so a "+08:00" bound would filter by date
// prefix and shift the day cut; UTC makes byte order equal time order, and
// PostgreSQL compares instants either way. Bucketing still happens in the owner's
// location in the service, so this changes nothing the user sees except the edges.
func utcWindow(from, to time.Time) (time.Time, time.Time) {
	return from.UTC(), to.UTC()
}

func (r *dashboardRepository) ListReviewLogs(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReviewLogRow, error) {
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
	var rows []*types.ReviewSessionRow
	err := r.db.WithContext(ctx).Table("review_sessions").
		Select("created_at, id, mode, status, planned_count AS planned, completed_count AS completed").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ?", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListReviewCards(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReviewCardRow, error) {
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
	var rows []*types.ReadingRunRow
	// The run itself has no title column; the originating session carries the
	// human-readable name shown in the board's day detail.
	err := r.db.WithContext(ctx).Table("reading_runs AS r").
		Select("r.created_at AS created_at, r.id AS id, r.session_id AS session_id, COALESCE(s.title, '') AS title, r.status AS status, r.step_count AS step_count, r.document_ids AS document_ids").
		Joins("LEFT JOIN sessions s ON s.id = r.session_id").
		Where("r.tenant_id = ? AND r.created_at >= ? AND r.created_at < ?", tenantID, from, to).
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListKnowledge(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.KnowledgeRow, error) {
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
	var rows []*types.ReviewLogDetailRow
	err := r.db.WithContext(ctx).Table("review_logs AS l").
		Select("l.reviewed_at AS reviewed_at, l.rating AS rating, l.card_id AS card_id, l.session_id AS session_id, COALESCE(c.question, '') AS question, COALESCE(c.group_id, '') AS group_id").
		Joins("LEFT JOIN review_cards c ON c.id = l.card_id").
		Where("l.tenant_id = ? AND l.reviewed_at >= ? AND l.reviewed_at < ?", tenantID, from, to).
		Order("l.reviewed_at ASC").
		Find(&rows).Error
	return rows, err
}

// ListReviewLogsBySession answers "what did this session grade". The activity
// timeline loads it only when a review-session row is expanded, so it is bounded by
// limit instead of a day window. review_logs carries tenant_id, no join anchor needed.
func (r *dashboardRepository) ListReviewLogsBySession(
	ctx context.Context, tenantID uint64, sessionID string, limit int,
) ([]*types.ReviewLogDetailRow, error) {
	var rows []*types.ReviewLogDetailRow
	err := r.db.WithContext(ctx).Table("review_logs AS l").
		Select("l.reviewed_at AS reviewed_at, l.rating AS rating, l.card_id AS card_id, l.session_id AS session_id, COALESCE(c.question, '') AS question, COALESCE(c.group_id, '') AS group_id").
		Joins("LEFT JOIN review_cards c ON c.id = l.card_id").
		Where("l.tenant_id = ? AND l.session_id = ?", tenantID, sessionID).
		Order("l.reviewed_at ASC").Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ListReadingStepsByRun lists the steps of one run. reading_run_steps has no tenant
// column, so the run row is the tenant anchor.
func (r *dashboardRepository) ListReadingStepsByRun(
	ctx context.Context, tenantID uint64, runID string, limit int,
) ([]*types.ReadingStepRow, error) {
	var rows []*types.ReadingStepRow
	err := r.db.WithContext(ctx).Table("reading_run_steps AS s").
		Select("s.run_id AS run_id, s.section_id AS section_id, s.action AS action, s.created_at AS created_at, COALESCE(sess.title, '') AS run_title, r.status AS run_status, r.session_id AS run_session_id, r.document_ids AS document_ids, r.plan AS plan").
		Joins("JOIN reading_runs r ON r.id = s.run_id").
		Joins("LEFT JOIN sessions sess ON sess.id = r.session_id").
		Where("r.tenant_id = ? AND s.run_id = ?", tenantID, runID).
		Order("s.created_at ASC").Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ListMessageDetailsBySession lists the questions asked in one session. Only user
// rows, matching the day drawer's rule.
func (r *dashboardRepository) ListMessageDetailsBySession(
	ctx context.Context, tenantID uint64, sessionID string, limit int,
) ([]*types.MessageDetailRow, error) {
	var rows []*types.MessageDetailRow
	err := r.db.WithContext(ctx).Table("messages AS m").
		Select("m.id AS id, m.created_at AS created_at, m.session_id AS session_id, m.content AS content").
		Joins("JOIN sessions s ON s.id = m.session_id").
		Where("s.tenant_id = ? AND m.session_id = ? AND m.role = ? AND m.deleted_at IS NULL", tenantID, sessionID, "user").
		Order("m.created_at ASC").Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ListChunksByKnowledge lists a document's chunks for the expand panel. Content is
// truncated in Go, not SQL, so PostgreSQL and SQLite behave identically.
func (r *dashboardRepository) ListChunksByKnowledge(
	ctx context.Context, tenantID uint64, knowledgeID string, limit int,
) ([]*types.ChunkDetailRow, error) {
	var rows []*types.ChunkDetailRow
	err := r.db.WithContext(ctx).Table("chunks").
		Select("created_at, id, chunk_index, content AS excerpt, chunk_type, is_enabled AS enabled").
		Where("tenant_id = ? AND knowledge_id = ? AND deleted_at IS NULL", tenantID, knowledgeID).
		Order("chunk_index ASC").Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ListMessageDetails reads the questions asked that day. Only user rows are
// returned: the drawer shows what was asked, not every answer.
func (r *dashboardRepository) ListMessageDetails(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.MessageDetailRow, error) {
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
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
	from, to = utcWindow(from, to)
	var rows []*types.ReadingStepRow
	err := r.db.WithContext(ctx).Table("reading_run_steps AS s").
		Select("s.run_id AS run_id, s.section_id AS section_id, s.action AS action, s.created_at AS created_at, COALESCE(sess.title, '') AS run_title, r.status AS run_status, r.session_id AS run_session_id, r.document_ids AS document_ids, r.plan AS plan").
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
// `filter` drops soft-deleted rows where the table has them: an annotation the
// owner deleted must not be counted as a note they made that day.
var readingNoteTables = []struct{ kind, table, filter string }{
	{"questions", "reading_questions", ""},
	{"conclusions", "reading_conclusions", ""},
	{"terms", "reading_terms", ""},
	{"contradictions", "reading_contradictions", ""},
	{"self_tests", "reading_self_tests", ""},
	{"feynman", "reading_feynman_attempts", ""},
	{"annotations", "reading_annotations", " AND status <> 'deleted'"},
}

func (r *dashboardRepository) ListReadingNoteCounts(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReadingNoteRow, error) {
	from, to = utcWindow(from, to)
	parts := make([]string, 0, len(readingNoteTables))
	args := make([]any, 0, len(readingNoteTables)*3)
	for _, entry := range readingNoteTables {
		parts = append(parts, "SELECT run_id AS run_id, ? AS kind, COUNT(*) AS count FROM "+entry.table+
			" WHERE tenant_id = ? AND created_at >= ? AND created_at < ?"+entry.filter+" GROUP BY run_id")
		args = append(args, entry.kind, tenantID, from, to)
	}
	var rows []*types.ReadingNoteRow
	err := r.db.WithContext(ctx).Raw(strings.Join(parts, " UNION ALL "), args...).Scan(&rows).Error
	return rows, err
}

// ListReadingAnnotations returns the highlights left that day. They are the only
// reading note that can be deep-linked (knowledge_id + chunk_id address a chunk);
// the document's knowledge base comes along so the drawer can build the route.
func (r *dashboardRepository) ListReadingAnnotations(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReadingAnnotationRow, error) {
	from, to = utcWindow(from, to)
	var rows []*types.ReadingAnnotationRow
	err := r.db.WithContext(ctx).Table("reading_annotations AS a").
		Select("a.id AS id, a.run_id AS run_id, a.quote AS quote, a.comment AS comment, a.knowledge_id AS knowledge_id, a.chunk_id AS chunk_id, a.created_at AS created_at, COALESCE(k.knowledge_base_id, '') AS knowledge_base_id").
		Joins("LEFT JOIN knowledges k ON k.id = a.knowledge_id").
		Where("a.tenant_id = ? AND a.created_at >= ? AND a.created_at < ? AND a.status <> ?", tenantID, from, to, "deleted").
		Order("a.created_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *dashboardRepository) ListSkillUsages(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.SkillUsageRow, error) {
	from, to = utcWindow(from, to)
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

// ListReviewSessionSources groups graded cards by the document they came from, per
// review session. review_logs carries tenant and time; review_card_sources is the only
// card→document link, and `status = 'active'` drops sources detached on re-parse.
func (r *dashboardRepository) ListReviewSessionSources(
	ctx context.Context, tenantID uint64, from, to time.Time,
) ([]*types.ReviewSessionSourceRow, error) {
	from, to = utcWindow(from, to)
	var rows []*types.ReviewSessionSourceRow
	err := r.db.WithContext(ctx).Table("review_logs AS l").
		Select("l.session_id AS session_id, s.knowledge_id AS knowledge_id, COUNT(*) AS graded").
		Joins("JOIN review_card_sources s ON s.card_id = l.card_id AND s.status = 'active' AND s.knowledge_id <> ''").
		Where("l.tenant_id = ? AND l.reviewed_at >= ? AND l.reviewed_at < ?", tenantID, from, to).
		Group("l.session_id, s.knowledge_id").
		Find(&rows).Error
	return rows, err
}
