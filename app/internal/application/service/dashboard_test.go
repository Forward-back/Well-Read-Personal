package service

import (
	"context"
	"strings"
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
		&types.ReviewCardSource{},
		&types.ReadingRun{},
		&types.ReadingRunStep{},
		&types.ReadingQuestionNode{},
		&types.ReadingConclusion{},
		&types.ReadingTerm{},
		&types.ReadingContradiction{},
		&types.ReadingSelfTest{},
		&types.ReadingFeynmanAttempt{},
		&types.ReadingAnnotation{},
		&types.AgentSkillUsage{},
		&types.TenantSkillCatalogEntity{},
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

// seedChatDay creates the rows both tests share: one chat session used on the 27th
// and revived on the 28th, plus graded cards, documents, a run and a skill call.
func seedChatDay(t *testing.T, db *gorm.DB) string {
	t.Helper()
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
	require.NoError(t, db.Create(&types.ReviewCard{
		ID: "c-1", TenantID: 1, GroupID: "g-1", CardType: "qa",
		Question: "退款窗口是几天", Answer: "7 天", Tags: types.JSON("[]"),
		QuestionHash: "h-1", DueAt: day(t, "2027-01-03T00:00:00Z"),
		CreatedAt: day(t, "2026-12-20T08:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.ReviewSession{
		ID: "rs-1", TenantID: 1, Mode: string(types.ReviewSessionModeDaily), Status: "expired",
		PlannedCardIDs: types.JSON("[]"), PlannedCount: 5, CompletedCount: 3,
		ReviewDay: day(t, "2026-12-27T10:00:00Z"),
		StartedAt: day(t, "2026-12-27T10:00:00Z"), CreatedAt: day(t, "2026-12-27T10:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Knowledge{
		ID: "k-1", TenantID: 1, KnowledgeBaseID: "kb-1", Title: "退款制度",
		ParseStatus: types.ParseStatusCompleted, CreatedAt: day(t, "2026-12-27T09:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Knowledge{
		ID: "k-2", TenantID: 1, KnowledgeBaseID: "kb-1", Title: "坏文件",
		ParseStatus: types.ParseStatusFailed, ErrorMessage: "docreader: unsupported font",
		CreatedAt: day(t, "2026-12-27T09:30:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Chunk{
		ID: "ck-1", TenantID: 1, KnowledgeID: "k-1", KnowledgeBaseID: "kb-1",
		Content: "c", CreatedAt: day(t, "2026-12-27T09:05:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Chunk{
		ID: "ck-2", TenantID: 1, KnowledgeID: "k-1", KnowledgeBaseID: "kb-1",
		Content: "d", CreatedAt: day(t, "2026-12-27T09:06:00Z"),
	}).Error)
	// Session.BeforeCreate mints a UUID, so the seeded ID is only known after the
	// insert; messages must reference the value that was actually stored or the
	// dashboard's sessions join finds nothing.
	chatSession := types.Session{
		TenantID: 1, UserID: "owner", Title: "退款问答",
		CreatedAt: day(t, "2026-12-27T13:00:00Z"),
	}
	require.NoError(t, db.Create(&chatSession).Error)
	require.NoError(t, db.Create(&types.Message{
		ID: "m-1", SessionID: chatSession.ID, RequestID: "r-1", Role: "user",
		Content: "退款窗口到底几天，跨月怎么算", CreatedAt: day(t, "2026-12-27T13:01:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.Message{
		ID: "m-2", SessionID: chatSession.ID, RequestID: "r-1", Role: "assistant", Content: "答",
		KnowledgeReferences: types.References{{KnowledgeID: "k-1"}},
		CreatedAt:           day(t, "2026-12-27T13:02:00Z"),
	}).Error)
	// The same session gets a second question two days later: the day drawer must
	// show it on the 28th even though the session was created on the 27th.
	require.NoError(t, db.Create(&types.Message{
		ID: "m-3", SessionID: chatSession.ID, RequestID: "r-2", Role: "user", Content: "追问",
		CreatedAt: day(t, "2026-12-28T03:00:00Z"),
	}).Error)
	// A run created earlier but worked on the 27th.
	olderRun := types.ReadingRun{
		ID: "run-0", TenantID: 1, SessionID: chatSession.ID, Status: types.ReadingRunReading,
		DocumentIDs: types.JSON(`["k-1"]`), Plan: types.JSON(`{}`),
		Notes: types.JSON(`{}`), Final: types.JSON(`{}`),
		StepCount: 9, CreatedAt: day(t, "2026-12-25T12:00:00Z"),
	}
	require.NoError(t, db.Create(&olderRun).Error)
	require.NoError(t, db.Create(&types.ReadingRun{
		ID: "run-1", TenantID: 1, SessionID: chatSession.ID, Status: types.ReadingRunFinished,
		DocumentIDs: types.JSON(`["k-1"]`),
		Plan:        types.JSON(`{"sections":[{"id":"sec-a","title":"退款窗口"},{"id":"sec-b","title":"争议处理长标题测试长标题测试长标题"}]}`),
		Notes:       types.JSON(`{}`), Final: types.JSON(`{}`),
		StepCount: 7, CreatedAt: day(t, "2026-12-27T12:00:00Z"),
	}).Error)
	for _, step := range []*types.ReadingRunStep{
		{ID: "s-1", RunID: "run-1", Seq: 1, Action: "question", SectionID: "sec-a",
			Question: types.JSON(`{}`), NotesPatch: types.JSON(`{}`), Citations: types.JSON(`[]`),
			Status: "done", CreatedAt: day(t, "2026-12-27T12:10:00Z")},
		{ID: "s-2", RunID: "run-1", Seq: 2, Action: "answer", SectionID: "sec-a",
			Question: types.JSON(`{}`), NotesPatch: types.JSON(`{}`), Citations: types.JSON(`[]`),
			Status: "done", CreatedAt: day(t, "2026-12-27T12:20:00Z")},
		{ID: "s-3", RunID: "run-1", Seq: 3, Action: "question", SectionID: "sec-b",
			Question: types.JSON(`{}`), NotesPatch: types.JSON(`{}`), Citations: types.JSON(`[]`),
			Status: "done", CreatedAt: day(t, "2026-12-27T12:30:00Z")},
		{ID: "s-4", RunID: "run-0", Seq: 4, Action: "question", SectionID: "sec-c",
			Question: types.JSON(`{}`), NotesPatch: types.JSON(`{}`), Citations: types.JSON(`[]`),
			Status: "done", CreatedAt: day(t, "2026-12-27T14:00:00Z")},
	} {
		require.NoError(t, db.Create(step).Error)
	}
	require.NoError(t, db.Create(&types.ReadingQuestionNode{
		ID: "rq-1", RunID: "run-1", TenantID: 1, SectionID: "sec-a", Text: "为什么",
		Options: types.JSON(`[]`), Evidence: types.JSON(`[]`),
		Status: "answered", CreatedAt: day(t, "2026-12-27T12:11:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.ReadingConclusion{
		ID: "rc-1", RunID: "run-1", TenantID: 1, Text: "结论", Evidence: types.JSON(`[]`),
		Gates: types.JSON(`{}`), Status: "confirmed",
		CreatedAt: day(t, "2026-12-27T12:40:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.ReadingAnnotation{
		ID: "ra-1", RunID: "run-1", TenantID: 1, SectionID: "sec-a", KnowledgeID: "k-1",
		ChunkID: "ck-1", Quote: "退款窗口为 7 天", Comment: "和合同不一致", Status: "active",
		CreatedAt: day(t, "2026-12-27T12:45:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.ReadingAnnotation{
		ID: "ra-x", RunID: "run-1", TenantID: 1, Quote: "已删除", Comment: "不应出现",
		Status: "deleted", CreatedAt: day(t, "2026-12-27T12:46:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.TenantSkillCatalogEntity{
		ID: "sk-1", TenantID: 1, Name: "wellread-rag-search",
	}).Error)
	require.NoError(t, db.Create(&types.AgentSkillUsage{
		ID: "u-1", TenantID: 1, SkillID: "sk-1", SessionID: chatSession.ID,
		CreatedAt: day(t, "2026-12-27T15:00:00Z"),
	}).Error)
	require.NoError(t, db.Create(&types.AgentSkillUsage{
		ID: "u-2", TenantID: 1, SkillID: "sk-1", SessionID: chatSession.ID,
		CreatedAt: day(t, "2026-12-27T15:05:00Z"),
	}).Error)
	agentSession := types.Session{
		TenantID: 1, UserID: "owner", Title: "智能体会话",
		Surface: types.AgentWorkspaceSurface, CreatedAt: day(t, "2026-12-28T02:00:00Z"),
	}
	require.NoError(t, db.Create(&agentSession).Error)
	// Another tenant must never leak into either endpoint.
	require.NoError(t, db.Create(&types.ReviewLog{
		ID: "log-x", TenantID: 2, CardID: "c-x", Rating: types.ReviewRatingEasy,
		ReviewedAt: day(t, "2026-12-27T10:00:00Z"), ClientRequestID: "req-x",
	}).Error)
	require.NoError(t, db.Create(&types.Message{
		ID: "m-x", SessionID: "other", RequestID: "r-x", Role: "user", Content: "别人",
		CreatedAt: day(t, "2026-12-27T13:30:00Z"),
	}).Error)
	return chatSession.ID
}

func TestDashboardSnapshotBucketsByLocalDay(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	seedChatDay(t, db)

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
	assert.Equal(t, int64(2), day27.Ingest.Chunks)
	assert.Equal(t, int64(1), day27.Reading.Runs)
	assert.Equal(t, int64(1), day27.Reading.Finished)
	assert.Equal(t, int64(7), day27.Reading.Steps, "the run's own lifetime step count, not the day's")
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

	assert.Equal(t, "2026-12-26", snapshot.From)
	assert.Equal(t, "2026-12-28", snapshot.To)
}

func TestDayDetailReturnsJumpableObjects(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	sessionID := seedChatDay(t, db)

	detail, err := svc.GetDayDetail(ctx, &types.DayRequest{Date: "2026-12-27", Zone: "Asia/Shanghai"})
	require.NoError(t, err)

	assert.Equal(t, "2026-12-27", detail.Date)
	assert.Equal(t, int64(2), detail.Stats.Review.Reviewed, "stats mirror the calendar cell")
	assert.Equal(t, int64(2), detail.Stats.Ingest.Chunks)

	// Review: the graded cards themselves, plus the session they were done in.
	require.Len(t, detail.Review.Cards, 2)
	assert.Equal(t, "c-1", detail.Review.Cards[0].CardID)
	assert.Equal(t, "退款窗口是几天", detail.Review.Cards[0].Question)
	assert.Equal(t, "g-1", detail.Review.Cards[0].GroupID)
	assert.Equal(t, string(types.ReviewRatingEasy), detail.Review.Cards[0].Rating)
	require.Len(t, detail.Review.Sessions, 1)
	assert.Equal(t, "今日队列", detail.Review.Sessions[0].Title, "mode maps to the reading name")
	assert.Equal(t, "interrupted", detail.Review.Sessions[0].Status, "expired is the board's word")
	assert.Equal(t, int64(3), detail.Review.Sessions[0].Count)
	assert.Equal(t, day(t, "2026-12-27T10:00:00Z"), detail.Review.Sessions[0].At,
		"the session enters the day's flow at its own start time")

	// Knowledge: chunk counts per document and the parse error.
	require.Len(t, detail.Knowledge, 2)
	assert.Equal(t, int64(2), detail.Knowledge[0].Chunks)
	assert.Empty(t, detail.Knowledge[0].ErrorMessage)
	assert.Equal(t, "k-1", detail.Knowledge[0].ThreadID, "a document is its own material branch")
	assert.Equal(t, "退款制度", detail.Knowledge[0].ThreadTitle)
	assert.Equal(t, "docreader: unsupported font", detail.Knowledge[1].ErrorMessage)
	assert.Equal(t, "kb-1", detail.Knowledge[1].KnowledgeBaseID)

	// Chats: one entry per session used that day, with the questions themselves.
	require.Len(t, detail.Chats, 1)
	assert.Equal(t, sessionID, detail.Chats[0].SessionID)
	assert.Equal(t, "退款问答", detail.Chats[0].Title)
	assert.Equal(t, int64(1), detail.Chats[0].Questions)
	assert.Equal(t, day(t, "2026-12-27T13:00:00Z"), detail.Chats[0].At, "the session starts at its creation moment")
	assert.Equal(t, "k-1", detail.Chats[0].ThreadID, "the answer cites one document, so the chat belongs to it")
	assert.Equal(t, "退款制度", detail.Chats[0].ThreadTitle)
	require.Len(t, detail.Chats[0].Items, 1)
	assert.Equal(t, "退款窗口到底几天，跨月怎么算", detail.Chats[0].Items[0].Excerpt)
	assert.NotEmpty(t, detail.Chats[0].Items[0].MessageID)

	// Reading: the run created that day and the older run merely worked on.
	require.Len(t, detail.Reading, 2)
	var run1, run0 *types.DayReadingRun
	for _, run := range detail.Reading {
		switch run.RunID {
		case "run-1":
			run1 = run
		case "run-0":
			run0 = run
		}
	}
	require.NotNil(t, run1, "the run created that day is listed")
	assert.Equal(t, "退款问答", run1.Title, "the run borrows its session title")
	assert.Equal(t, int64(3), run1.Steps)
	assert.Equal(t, day(t, "2026-12-27T12:30:00Z"), run1.At, "the run sits at its latest move that day")
	assert.Equal(t, "k-1", run1.ThreadID, "the run hangs off the document it reads")
	assert.Equal(t, "退款制度", run1.ThreadTitle)
	require.Len(t, run1.Sections, 2)
	assert.Equal(t, "sec-a", run1.Sections[0].SectionID)
	assert.Equal(t, "退款窗口", run1.Sections[0].Title)
	assert.Equal(t, "争议处理长标题测试长标题测试长标题", run1.Sections[1].Title)
	assert.Equal(t, int64(2), run1.Sections[0].Actions)
	assert.Equal(t, int64(1), run1.Notes.Questions)
	assert.Equal(t, int64(1), run1.Notes.Conclusions)
	assert.Equal(t, int64(1), run1.Notes.Annotations, "deleted annotations stay out")
	require.Len(t, run1.Annotations, 1)
	assert.Equal(t, "ck-1", run1.Annotations[0].ChunkID, "the note can deep-link to its chunk")
	assert.Equal(t, "kb-1", run1.Annotations[0].KnowledgeBaseID, "the drawer needs the KB id for the route")
	require.NotNil(t, run0, "the older run worked on that day is listed too")
	assert.Equal(t, day(t, "2026-12-27T14:00:00Z"), run0.At, "the old run sits at its step of the day")
	assert.Equal(t, "k-1", run0.ThreadID)
	assert.Equal(t, "退款制度", run0.ThreadTitle)

	// Skills: usage is counted per skill, named through the catalog, with every call timed.
	require.Len(t, detail.Skills, 1)
	assert.Equal(t, "wellread-rag-search", detail.Skills[0].SkillName)
	assert.Equal(t, int64(2), detail.Skills[0].Count)
	assert.Equal(t, []string{sessionID}, detail.Skills[0].Sessions)
	require.Len(t, detail.Skills[0].Calls, 2)
	assert.Equal(t, day(t, "2026-12-27T15:00:00Z"), detail.Skills[0].Calls[0].At)
	assert.Equal(t, day(t, "2026-12-27T15:05:00Z"), detail.Skills[0].Calls[1].At)
	assert.Equal(t, sessionID, detail.Skills[0].Calls[0].SessionID)
	assert.Equal(t, "k-1", detail.Skills[0].Calls[0].ThreadID, "a skill call inherits its session's material")
	assert.Equal(t, "退款制度", detail.Skills[0].Calls[0].ThreadTitle)
}

func TestDayDetailFollowsLocalDayAndRevivesSessions(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	sessionID := seedChatDay(t, db)

	// 03:00Z on the 28th is 11:00 locally, so it belongs to the 28th, not the 27th.
	detail, err := svc.GetDayDetail(ctx, &types.DayRequest{Date: "2026-12-28", Zone: "Asia/Shanghai"})
	require.NoError(t, err)
	require.Len(t, detail.Chats, 2, "the revived chat and the new Agent session are both traceable")
	assert.Equal(t, sessionID, detail.Chats[0].SessionID,
		"a session created earlier still shows on the day it was used")
	assert.Equal(t, int64(1), detail.Chats[0].Questions)
	assert.Equal(t, day(t, "2026-12-28T03:00:00Z"), detail.Chats[0].At,
		"a revived session sits at its first message of the day")
	assert.Equal(t, "追问", detail.Chats[0].Items[0].Excerpt)
	var agentConv *types.DayConversation
	for _, conv := range detail.Chats {
		if conv.Surface == types.AgentWorkspaceSurface {
			agentConv = conv
		}
	}
	require.NotNil(t, agentConv, "Agent sessions reach the drawer even though the board counts them in their own lane")
	assert.Equal(t, int64(0), agentConv.Questions)
	assert.Equal(t, day(t, "2026-12-28T02:00:00Z"), agentConv.At)
	assert.Empty(t, agentConv.ThreadID, "an Agent session that cites nothing rides the trunk")
	assert.Equal(t, int64(1), detail.Stats.Agent.Sessions)
	assert.Equal(t, int64(0), detail.Stats.Chat.Sessions, "the Agent session is not double-counted as a chat session")
	assert.Empty(t, detail.Knowledge, "the other day's documents stay out")
}

func TestDayDetailCapsEachListAndRejectsBadDates(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	sessionID := seedChatDay(t, db)

	base := day(t, "2026-12-27T01:00:00Z")
	for i := 0; i < dayDetailLimit+30; i++ {
		require.NoError(t, db.Create(&types.Message{
			ID: uuid.NewString(), SessionID: sessionID, RequestID: uuid.NewString(),
			Role: "user", Content: "问题", CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}).Error)
	}

	detail, err := svc.GetDayDetail(ctx, &types.DayRequest{Date: "2026-12-27", Zone: "UTC"})
	require.NoError(t, err)
	require.Len(t, detail.Chats, 1)
	assert.Len(t, detail.Chats[0].Items, dayDetailLimit)
	assert.True(t, detail.Chats[0].Truncated)
	assert.Equal(t, int64(dayDetailLimit+31), detail.Chats[0].Questions,
		"the count stays honest even when the list is capped")

	_, err = svc.GetDayDetail(ctx, &types.DayRequest{Date: "27-12-2026"})
	assert.Error(t, err)
	_, err = svc.GetDayDetail(ctx, &types.DayRequest{Zone: "Mars/Olympus"})
	assert.Error(t, err)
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

func TestDashboardSnapshotClampsWindow(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	base := time.Now().UTC().AddDate(0, 0, -3)
	base = time.Date(base.Year(), base.Month(), base.Day(), 9, 0, 0, 0, time.UTC)
	for i := 0; i < 40; i++ {
		require.NoError(t, db.Create(&types.Knowledge{
			ID: uuid.NewString(), TenantID: 1, KnowledgeBaseID: "kb-1",
			Title: "doc", ParseStatus: types.ParseStatusCompleted,
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}).Error)
	}

	snapshot, err := svc.GetSnapshot(ctx, &types.DashboardRequest{Days: 400, Zone: "UTC"})
	require.NoError(t, err)
	assert.Len(t, snapshot.Days, dashboardMaxDays)
	assert.Equal(t, base.Format("2006-01-02"), snapshot.Days[dashboardMaxDays-4].Date)
}

// TestTimelineListsObjectsAndExpandsChildren covers the activity graph: object-level
// nodes with their counts and chain links, plus the sub-events served on expand.
func TestTimelineListsObjectsAndExpandsChildren(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	sessionID := seedChatDay(t, db)

	// A card graded inside the review session (and the same session graded by another
	// tenant, which must never come back).
	require.NoError(t, db.Create(&types.ReviewLog{
		ID: "log-s", TenantID: 1, CardID: "c-1", SessionID: "rs-1",
		Rating: types.ReviewRatingEasy, ReviewedAt: day(t, "2026-12-27T10:05:00Z"),
		ClientRequestID: "req-s",
	}).Error)
	require.NoError(t, db.Create(&types.ReviewLog{
		ID: "log-s2", TenantID: 2, CardID: "c-x", SessionID: "rs-1",
		Rating: types.ReviewRatingForgot, ReviewedAt: day(t, "2026-12-27T10:06:00Z"),
		ClientRequestID: "req-s2",
	}).Error)

	snapshot, err := svc.GetTimeline(ctx, &types.TimelineRequest{Days: 30, Zone: "Asia/Shanghai"})
	require.NoError(t, err)

	byID := timelineIndex(snapshot.Nodes)

	session := byID["review_session:rs-1"]
	require.NotNil(t, session, "a review session is a node of its own")
	assert.Equal(t, types.TimelineModuleReview, session.Module)
	assert.Equal(t, "今日队列", session.Title)
	assert.Equal(t, "interrupted", session.Status, "the board's word for expired")
	assert.Equal(t, int64(3), session.Count)
	assert.Equal(t, "2026-12-27", session.Date, "the node is bucketed by the owner's local day")
	assert.Empty(t, session.ParentID, "a top-level object has no parent")

	doc := byID["document:k-1"]
	require.NotNil(t, doc)
	assert.Equal(t, types.TimelineModuleIngest, doc.Module)
	assert.Equal(t, int64(2), doc.Count, "the count is the document's chunks")
	assert.Equal(t, "kb-1", doc.KnowledgeBaseID)
	assert.Equal(t, "k-1", doc.ThreadID, "a document is its own branch")
	assert.Equal(t, "退款制度", doc.ThreadTitle)

	failed := byID["document:k-2"]
	require.NotNil(t, failed)
	assert.Equal(t, string(types.ParseStatusFailed), failed.Status)

	run := byID["reading_run:run-1"]
	require.NotNil(t, run)
	assert.Equal(t, types.TimelineModuleReading, run.Module)
	assert.Equal(t, int64(7), run.Count, "a run carries its step count")
	assert.Equal(t, sessionID, run.SessionID)
	assert.Equal(t, "k-1", run.ThreadID, "the run hangs off the document it reads")
	assert.Equal(t, "退款制度", run.ThreadTitle, "the branch is labelled with the document")

	chat := byID["chat_session:"+sessionID]
	require.NotNil(t, chat)
	assert.Equal(t, types.TimelineModuleChat, chat.Module)
	assert.Equal(t, "退款问答", chat.Title)
	assert.Equal(t, int64(2), chat.Count, "both questions asked in the window are counted")
	assert.Equal(t, "k-1", chat.ThreadID, "every citation in the session points at one document")

	var agentNodes, skillNodes int
	for _, node := range snapshot.Nodes {
		switch node.Kind {
		case types.TimelineKindAgentSession:
			agentNodes++
			assert.Empty(t, node.ThreadID, "the agent session cited nothing, so it rides the trunk")
		case types.TimelineKindSkillUsage:
			skillNodes++
			assert.Empty(t, node.ParentID,
				"the skill was used in a chat session, so it starts its own chain")
			assert.Equal(t, sessionID, node.SessionID)
			assert.Equal(t, "k-1", node.ThreadID, "a skill usage inherits its session's thread")
		}
		assert.NotContains(t, node.Title, "别人", "another tenant's rows stay out")
	}
	assert.Equal(t, 1, agentNodes, "the seeded agent session is listed")
	assert.Equal(t, 2, skillNodes)

	for i := 1; i < len(snapshot.Nodes); i++ {
		assert.False(t, snapshot.Nodes[i].At.After(snapshot.Nodes[i-1].At),
			"nodes are ordered newest first")
	}

	cards, err := svc.GetTimelineChildren(ctx,
		&types.TimelineNodeRequest{ID: "review_session:rs-1", Zone: "Asia/Shanghai"})
	require.NoError(t, err)
	require.Len(t, cards.Items, 1, "only this tenant's graded card in that session")
	assert.Equal(t, types.TimelineKindReviewCard, cards.Items[0].Kind)
	assert.Equal(t, "review_session:rs-1", cards.Items[0].ParentID)
	assert.Equal(t, string(types.ReviewRatingEasy), cards.Items[0].Sub)
	assert.Equal(t, "退款窗口是几天", cards.Items[0].Title)

	steps, err := svc.GetTimelineChildren(ctx,
		&types.TimelineNodeRequest{ID: "reading_run:run-1"})
	require.NoError(t, err)
	require.Len(t, steps.Items, 3, "the older run's step stays out")
	assert.Equal(t, "question", steps.Items[0].Sub)
	assert.True(t, strings.HasPrefix(steps.Items[0].ID, types.TimelineKindReadingStep+timelineNodeSep))
	assert.Equal(t, "reading_run:run-1", steps.Items[0].ParentID)
	assert.False(t, steps.Truncated)

	chunks, err := svc.GetTimelineChildren(ctx,
		&types.TimelineNodeRequest{ID: "document:k-1"})
	require.NoError(t, err)
	require.Len(t, chunks.Items, 2)
	assert.Equal(t, types.TimelineKindChunk, chunks.Items[0].Kind)
	assert.Equal(t, "document:k-1", chunks.Items[0].ParentID)

	questions, err := svc.GetTimelineChildren(ctx,
		&types.TimelineNodeRequest{ID: "chat_session:" + sessionID})
	require.NoError(t, err)
	require.Len(t, questions.Items, 2, "assistant messages are not events")
	assert.Equal(t, types.TimelineKindQuestion, questions.Items[0].Kind)

	_, err = svc.GetTimelineChildren(ctx, &types.TimelineNodeRequest{ID: "bogus"})
	assert.Error(t, err, "a node id without kind prefix is rejected")
	_, err = svc.GetTimelineChildren(ctx, &types.TimelineNodeRequest{ID: "chunk:ck-1"})
	assert.Error(t, err, "a leaf kind has no children to expand")
	_, err = svc.GetTimeline(ctx, &types.TimelineRequest{Zone: "Mars/Olympus"})
	assert.Error(t, err)
}

// TestTimelineThreadNeedsADominantSource proves a review session only becomes a
// document's branch when that document carries most of the graded cards. A session that
// worked the whole due queue stays on the trunk rather than pretending it was about one
// file, which is what keeps the graph's main line readable.
func TestTimelineThreadNeedsADominantSource(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	seedChatDay(t, db)

	for _, id := range []string{"rs-2", "rs-3"} {
		require.NoError(t, db.Create(&types.ReviewSession{
			ID: id, TenantID: 1, Mode: string(types.ReviewSessionModeManual), Status: "finished",
			PlannedCardIDs: types.JSON("[]"), PlannedCount: 5, CompletedCount: 5,
			ReviewDay: day(t, "2026-12-28T10:00:00Z"),
			StartedAt: day(t, "2026-12-28T10:00:00Z"), CreatedAt: day(t, "2026-12-28T10:00:00Z"),
		}).Error)
	}
	for _, id := range []string{"k-9", "k-8"} {
		require.NoError(t, db.Create(&types.Knowledge{
			ID: id, TenantID: 1, KnowledgeBaseID: "kb-1", Title: "文档 " + id,
			ParseStatus: types.ParseStatusCompleted, CreatedAt: day(t, "2026-12-26T09:00:00Z"),
		}).Error)
	}
	// rs-2 concentrates (3 of 5 cards from k-1); rs-3 spreads over three documents with no
	// document reaching the share.
	graded := []struct{ session, card, doc string }{
		{"rs-2", "c-a", "k-1"}, {"rs-2", "c-b", "k-1"}, {"rs-2", "c-c", "k-1"},
		{"rs-2", "c-d", "k-9"}, {"rs-2", "c-e", "k-9"},
		{"rs-3", "c-f", "k-1"}, {"rs-3", "c-g", "k-1"}, {"rs-3", "c-h", "k-9"},
		{"rs-3", "c-i", "k-9"}, {"rs-3", "c-j", "k-8"},
	}
	for _, g := range graded {
		require.NoError(t, db.Create(&types.ReviewCard{
			ID: g.card, TenantID: 1, GroupID: "g-2", CardType: "qa",
			Question: "问题 " + g.card, Answer: "答", Tags: types.JSON("[]"),
			QuestionHash: "h-" + g.card, DueAt: day(t, "2027-01-05T00:00:00Z"),
			CreatedAt: day(t, "2026-12-20T08:00:00Z"),
		}).Error)
		require.NoError(t, db.Create(&types.ReviewCardSource{
			ID: "src-" + g.card, TenantID: 1, CardID: g.card, SourceType: "knowledge",
			KnowledgeID: g.doc, IsPrimary: true, Status: "active",
		}).Error)
		require.NoError(t, db.Create(&types.ReviewLog{
			ID: "log-" + g.card, TenantID: 1, CardID: g.card, SessionID: g.session,
			Rating: types.ReviewRatingEasy, ReviewedAt: day(t, "2026-12-28T10:30:00Z"),
			ClientRequestID: "req-" + g.card,
		}).Error)
	}

	snapshot, err := svc.GetTimeline(ctx, &types.TimelineRequest{Days: 30, Zone: "Asia/Shanghai"})
	require.NoError(t, err)
	byID := timelineIndex(snapshot.Nodes)

	concentrated := byID["review_session:rs-2"]
	require.NotNil(t, concentrated)
	assert.Equal(t, "k-1", concentrated.ThreadID, "three of five graded cards come from one document")
	assert.Equal(t, "退款制度", concentrated.ThreadTitle, "the branch label is the document's own title")

	mixed := byID["review_session:rs-3"]
	require.NotNil(t, mixed)
	assert.Empty(t, mixed.ThreadID, "no document reaches the share, so the session rides the trunk")
	assert.Empty(t, mixed.ThreadTitle)

	// The day drawer uses the same thread resolution, so a branch there matches the graph.
	detail, err := svc.GetDayDetail(ctx, &types.DayRequest{Date: "2026-12-28", Zone: "Asia/Shanghai"})
	require.NoError(t, err)
	sessionThreads := make(map[string]string, len(detail.Review.Sessions))
	for _, item := range detail.Review.Sessions {
		sessionThreads[item.ID] = item.ThreadID
	}
	assert.Equal(t, "k-1", sessionThreads["rs-2"], "the drawer resolves the same branch as the activity page")
	assert.Empty(t, sessionThreads["rs-3"])
	cardThreads := make(map[string]string, len(detail.Review.Cards))
	for _, card := range detail.Review.Cards {
		cardThreads[card.CardID] = card.ThreadID
	}
	assert.Equal(t, "k-1", cardThreads["c-a"], "a graded card follows its session's material")
	assert.Empty(t, cardThreads["c-f"], "cards graded in a mixed session stay on the trunk")
}

// TestTimelineChildrenCapAtLimit proves the expand query is bounded.
func TestTimelineChildrenCapAtLimit(t *testing.T) {
	svc, db, ctx := setupDashboardTest(t)
	sessionID := seedChatDay(t, db)

	base := day(t, "2026-12-27T01:00:00Z")
	for i := 0; i < timelineChildLimit+10; i++ {
		require.NoError(t, db.Create(&types.Message{
			ID: uuid.NewString(), SessionID: sessionID, RequestID: uuid.NewString(),
			Role: "user", Content: "问题", CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}).Error)
	}

	questions, err := svc.GetTimelineChildren(ctx,
		&types.TimelineNodeRequest{ID: "chat_session:" + sessionID, Zone: "UTC"})
	require.NoError(t, err)
	assert.Len(t, questions.Items, timelineChildLimit)
	assert.True(t, questions.Truncated)

	snapshot, err := svc.GetTimeline(ctx, &types.TimelineRequest{Days: 1, Zone: "UTC"})
	require.NoError(t, err)
	assert.False(t, snapshot.Truncated, "yesterday's objects are far below the node cap")
	assert.Empty(t, snapshot.Nodes, "the seeded days are outside a one-day window")
}

// timelineIndex keys nodes by their composite ID so assertions read by object.
func timelineIndex(nodes []*types.TimelineNode) map[string]*types.TimelineNode {
	byID := make(map[string]*types.TimelineNode, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	return byID
}
