package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/application/repository"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

func setupDashboardTest(t *testing.T) (interfaces.DashboardService, *gorm.DB, context.Context) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared&_busy_timeout=5000"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(
		&types.ReviewLog{},
		&types.ReviewSession{},
		&types.ReviewCard{},
		&types.ReadingRun{},
		&types.Knowledge{},
		&types.Chunk{},
		&types.Session{},
		&types.Message{},
		&types.AgentWorkspace{},
	))
	return NewDashboardService(repository.NewDashboardRepository(db)), db, types.WithExecutionTenant(context.Background(), 1)
}

func day(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	require.NoError(t, err)
	return parsed
}

func TestDashboardSnapshotBucketsByLocalDay(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)

	require.NoError(t, db.Create(&types.ReviewLog{
		ID: "log-1", TenantID: 1, CardID: "c-1", Rating: types.ReviewRatingEasy,
		ReviewedAt: day(t, "2026-12-27T10:00:00Z"), ClientRequestID: "req-1",
	}).Error)
	require.NoError(t, db.Create(&types.ReviewLog{
		ID: "log-2", TenantID: 1, CardID: "c-2", Rating: types.ReviewRatingForgot,
		ReviewedAt: day(t, "2026-12-27T11:00:00Z"), ClientRequestID: "req-2",
	}).Error)
	// 20:00Z is already the next calendar day in Asia/Shanghai (UTC+8).
	require.NoError(t, db.Create(&types.ReviewLog{
		ID: "log-3", TenantID: 1, CardID: "c-3", Rating: types.ReviewRatingRemembered,
		ReviewedAt: day(t, "2026-12-27T20:00:00Z"), ClientRequestID: "req-3",
	}).Error)
	require.NoError(t, db.Create(&types.ReviewSession{
		ID: "rs-1", TenantID: 1, Mode: "queue", Status: "completed",
		PlannedCardIDs: types.JSON("[]"), PlannedCount: 5, CompletedCount: 5,
		ReviewDay: day(t, "2026-12-27T10:00:00Z"),
		StartedAt: day(t, "2026-12-27T10:00:00Z"), CreatedAt: day(t, "2026-12-27T10:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Knowledge{
		ID: "k-1", TenantID: 1, KnowledgeBaseID: "kb-1", Title: "退款制度",
		ParseStatus: types.ParseStatusCompleted, CreatedAt: day(t, "2026-12-27T09:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Knowledge{
		ID: "k-2", TenantID: 1, KnowledgeBaseID: "kb-1", Title: "坏文件",
		ParseStatus: types.ParseStatusFailed, CreatedAt: day(t, "2026-12-27T09:30:00Z"),
	}).Error)
	// Session.BeforeCreate mints a UUID, so the seeded ID is only known after the
	// insert; messages must reference the value that was actually stored or the
	// dashboard's sessions join finds nothing.
	chatSession := types.Session{
		TenantID: 1, UserID: "owner", Title: "退款问答",
		CreatedAt: day(t, "2026-12-27T13:00:00Z"),
	}
	require.NoError(t, db.Create(&chatSession).Error)
	require.NoError(t, db.Create(&types.ReadingRun{
		ID: "run-1", TenantID: 1, SessionID: chatSession.ID, Status: types.ReadingRunFinished,
		DocumentIDs: types.JSON(`["k-1"]`), Plan: types.JSON(`{}`),
		Notes: types.JSON(`{}`), Final: types.JSON(`{}`),
		StepCount: 7, CreatedAt: day(t, "2026-12-27T12:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Message{
		ID: "m-1", SessionID: chatSession.ID, RequestID: "r-1", Role: "user", Content: "问",
		CreatedAt: day(t, "2026-12-27T13:01:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Message{
		ID: "m-2", SessionID: chatSession.ID, RequestID: "r-1", Role: "assistant", Content: "答",
		KnowledgeReferences: types.References{{KnowledgeID: "k-1"}},
		CreatedAt:           day(t, "2026-12-27T13:02:00Z"),
	}).Error)
	// The same session gets a second question two days later. The board must show
	// a jump target on both days, not only on the day the session was created.
	require.NoError(t, db.Create(&types.Message{
		ID: "m-3", SessionID: chatSession.ID, RequestID: "r-2", Role: "user", Content: "追问",
		CreatedAt: day(t, "2026-12-28T03:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.ReviewCard{
		ID: "c-9", TenantID: 1, GroupID: "g-1", CardType: "qa",
		Question: "退款窗口是几天", Answer: "7 天", Tags: types.JSON("[]"),
		QuestionHash: "h-9", DueAt: day(t, "2027-01-03T00:00:00Z"),
		CreatedAt:    day(t, "2026-12-27T08:00:00Z"),
	}).Error)
	agentSession := types.Session{
		TenantID: 1, UserID: "owner", Title: "智能体会话",
		Surface: types.AgentWorkspaceSurface, CreatedAt: day(t, "2026-12-28T02:00:00Z"),
	}
	require.NoError(t, db.Create(&agentSession).Error)
	// Another tenant must never leak into the snapshot.
	require.NoError(t, db.Create(&types.ReviewLog{
		ID: "log-x", TenantID: 2, CardID: "c-x", Rating: types.ReviewRatingEasy,
		ReviewedAt: day(t, "2026-12-27T10:00:00Z"), ClientRequestID: "req-x",
	}).Error)

	snapshot, err := svc.GetSnapshot(ctx, &types.DashboardRequest{
		From: "2026-12-26", To: "2026-12-28", Zone: "Asia/Shanghai",
	})
	require.NoError(t, err)

	require.Len(t, snapshot.Days, 3)
	assert.Equal(t, "2026-12-26", snapshot.Days[0].Date)
	assert.Zero(t, snapshot.Days[0].Review.Reviewed, "empty days are emitted for gap rendering")
	assert.Nil(t, snapshot.Days[0].Review.Retention, "no graded cards means no retention figure")

	day27 := snapshot.Days[1]
	assert.Equal(t, "2026-12-27", day27.Date)
	assert.Equal(t, int64(2), day27.Review.Reviewed)
	assert.Equal(t, int64(1), day27.Review.Easy)
	assert.Equal(t, int64(1), day27.Review.Forgot)
	assert.Equal(t, int64(1), day27.Review.Sessions)
	require.NotNil(t, day27.Review.Retention)
	assert.Equal(t, 50, *day27.Review.Retention)
	assert.Equal(t, int64(2), day27.Ingest.Documents)
	assert.Equal(t, int64(1), day27.Ingest.Completed)
	assert.Equal(t, int64(1), day27.Ingest.Failed)
	assert.Equal(t, int64(1), day27.Reading.Runs)
	assert.Equal(t, int64(1), day27.Reading.Finished)
	assert.Equal(t, int64(7), day27.Reading.Steps)
	assert.Equal(t, int64(1), day27.Chat.Sessions)
	assert.Equal(t, int64(1), day27.Chat.Questions)
	assert.Equal(t, int64(1), day27.Chat.Answers)
	assert.Equal(t, int64(1), day27.Chat.Citations)

	day28 := snapshot.Days[2]
	assert.Equal(t, "2026-12-28", day28.Date)
	assert.Equal(t, int64(1), day28.Review.Reviewed, "UTC evening rolls into the next local day")
	assert.Equal(t, int64(1), day28.Agent.Sessions)
	require.NotNil(t, day28.Review.Retention, "the rolled-over log is graded on the 28th locally")
	assert.Equal(t, 100, *day28.Review.Retention)

	byKind := map[string]int{}
	for _, item := range snapshot.Items {
		byKind[item.Kind]++
	}
	assert.Equal(t, 2, byKind[types.DashboardItemDocument])
	assert.Equal(t, 1, byKind[types.DashboardItemReadingRun])
	assert.Equal(t, 1, byKind[types.DashboardItemReviewSession])
	assert.Equal(t, 2, byKind[types.DashboardItemChatSession],
		"one target per day the session was actually used")
	assert.Equal(t, 1, byKind[types.DashboardItemAgentSession])
	assert.Equal(t, 1, byKind[types.DashboardItemReviewCard])
	chatByDate := map[string]*types.DashboardItem{}
	for _, item := range snapshot.Items {
		if item.Kind == types.DashboardItemChatSession {
			chatByDate[item.Date] = item
		}
	}
	require.Contains(t, chatByDate, "2026-12-28")
	assert.Equal(t, int64(1), chatByDate["2026-12-28"].Count, "count is that day's questions")
	assert.Equal(t, "退款问答", chatByDate["2026-12-28"].Title, "the revived item keeps the session title")
	assert.False(t, snapshot.Truncated)
	assert.Equal(t, "2026-12-26", snapshot.From)
	assert.Equal(t, "2026-12-28", snapshot.To)
}

func TestDashboardSnapshotRejectsBadRequests(t *testing.T) {
	svc, _, ctx := setupDashboardTest(t)

	_, err := svc.GetSnapshot(ctx, &types.DashboardRequest{Zone: "Mars/Olympus"})
	assert.Error(t, err)

	_, err = svc.GetSnapshot(ctx, &types.DashboardRequest{From: "27-12-2026"})
	assert.Error(t, err)

	_, err = svc.GetSnapshot(ctx, &types.DashboardRequest{From: "2026-12-28", To: "2026-12-01"})
	assert.Error(t, err)
}

func TestDashboardSnapshotCapsItemsAndClampsWindow(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	// Anchored on the real clock so the seeded rows stay inside the clamped
	// 120-day window regardless of when the suite runs.
	base := time.Now().UTC().AddDate(0, 0, -3)
	base = time.Date(base.Year(), base.Month(), base.Day(), 9, 0, 0, 0, time.UTC)
	for i := 0; i < dashboardItemLimit+40; i++ {
		require.NoError(t, db.Create(&types.Knowledge{
			ID: uuid.NewString(), TenantID: 1, KnowledgeBaseID: "kb-1",
			Title: "doc", ParseStatus: types.ParseStatusCompleted,
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}).Error)
	}

	snapshot, err := svc.GetSnapshot(ctx, &types.DashboardRequest{Days: 400, Zone: "UTC"})
	require.NoError(t, err)
	assert.LessOrEqual(t, len(snapshot.Items), dashboardItemLimit)
	assert.True(t, snapshot.Truncated)
	assert.Len(t, snapshot.Days, dashboardMaxDays)
	assert.Equal(t, base.Format("2006-01-02"), snapshot.Items[0].Date, "newest items first")
}
