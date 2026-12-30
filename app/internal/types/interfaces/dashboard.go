package interfaces

import (
	"context"
	"time"

	"gaze/internal/types"
)

// DashboardRepository reads the raw activity rows behind the personal board.
// Everything is scoped by tenant and by a half-open time window.
type DashboardRepository interface {
	ListReviewLogs(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReviewLogRow, error)
	ListReviewSessions(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReviewSessionRow, error)
	ListReviewCards(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReviewCardRow, error)
	ListReadingRuns(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReadingRunRow, error)
	ListKnowledge(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.KnowledgeRow, error)
	ListChunks(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ChunkRow, error)
	ListSessions(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.SessionRow, error)
	ListMessages(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.MessageRow, error)
	ListAgentWorkspaces(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.AgentWorkspaceRow, error)
	// Day-detail reads. They run on a single-day window only, so they may carry the
	// heavier columns (message content, parse errors) that the calendar window skips.
	ListReviewLogDetails(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReviewLogDetailRow, error)
	ListMessageDetails(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.MessageDetailRow, error)
	ListKnowledgeDetails(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.KnowledgeDetailRow, error)
	ListReadingSteps(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReadingStepRow, error)
	ListReadingNoteCounts(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReadingNoteRow, error)
	ListReadingAnnotations(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.ReadingAnnotationRow, error)
	ListSkillUsages(ctx context.Context, tenantID uint64, from, to time.Time) ([]*types.SkillUsageRow, error)
}

// DashboardService aggregates those rows into the landing-page board snapshot.
type DashboardService interface {
	GetSnapshot(ctx context.Context, req *types.DashboardRequest) (*types.DashboardSnapshot, error)
	GetDayDetail(ctx context.Context, req *types.DayRequest) (*types.DayDetail, error)
}
