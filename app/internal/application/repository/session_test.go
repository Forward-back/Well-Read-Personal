package repository

import (
	"context"
	"testing"
	"time"

	apperrors "gaze/internal/errors"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type testSessionMessage struct {
	ID        string `gorm:"primaryKey"`
	SessionID string
	Role      string
	Content   string
	CreatedAt time.Time
	DeletedAt gorm.DeletedAt
}

func (testSessionMessage) TableName() string { return "messages" }

func newSessionRepositoryForTest(t *testing.T) (interfaces.SessionRepository, *gorm.DB) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Session{}, &testSessionMessage{}))

	return NewSessionRepository(db), db
}

func createSessionForTest(t *testing.T, db *gorm.DB, tenantID uint64, userID string) *types.Session {
	t.Helper()

	session := &types.Session{
		TenantID: tenantID,
		UserID:   userID,
		Title:    userID + " session",
	}
	if userID == "" {
		session.Title = "legacy tenant session"
	}
	require.NoError(t, db.Create(session).Error)

	return session
}

func countActiveSessionsForTest(t *testing.T, db *gorm.DB, id string) int64 {
	t.Helper()

	var count int64
	require.NoError(t, db.Model(&types.Session{}).Where("id = ?", id).Count(&count).Error)
	return count
}

func sessionIDsForTest(sessions []*types.Session) []string {
	ids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		ids = append(ids, session.ID)
	}
	return ids
}

func TestSessionRepositoryGetAndListHonorUserScope(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	ctx := context.Background()
	aliceSession := createSessionForTest(t, db, 1, "alice")
	bobSession := createSessionForTest(t, db, 1, "bob")
	legacySession := createSessionForTest(t, db, 1, "")
	_ = createSessionForTest(t, db, 2, "bob")

	_, err := repo.Get(ctx, 1, "bob", aliceSession.ID)
	require.ErrorIs(t, err, apperrors.ErrSessionNotFound)

	got, err := repo.Get(ctx, 1, "bob", bobSession.ID)
	require.NoError(t, err)
	require.Equal(t, bobSession.ID, got.ID)

	got, err = repo.Get(ctx, 1, "bob", legacySession.ID)
	require.NoError(t, err)
	require.Equal(t, legacySession.ID, got.ID)

	sessions, err := repo.GetByTenantID(ctx, 1, "bob")
	require.NoError(t, err)
	require.ElementsMatch(t, []string{bobSession.ID, legacySession.ID}, sessionIDsForTest(sessions))

	paged, total, err := repo.GetPagedByTenantID(ctx, 1, "bob", &types.Pagination{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.ElementsMatch(t, []string{bobSession.ID, legacySession.ID}, sessionIDsForTest(paged))
}

func TestSessionRepositoryUpdateHonorsUserScope(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	ctx := context.Background()
	aliceSession := createSessionForTest(t, db, 1, "alice")

	rows, err := repo.Update(ctx, &types.Session{
		ID:       aliceSession.ID,
		TenantID: aliceSession.TenantID,
		Title:    "bob update attempt",
	}, "bob")
	require.NoError(t, err)
	require.Zero(t, rows)

	var unchanged types.Session
	require.NoError(t, db.First(&unchanged, "id = ?", aliceSession.ID).Error)
	require.Equal(t, aliceSession.Title, unchanged.Title)

	rows, err = repo.Update(ctx, &types.Session{
		ID:       aliceSession.ID,
		TenantID: aliceSession.TenantID,
		Title:    "alice updated session",
	}, "alice")
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)

	var changed types.Session
	require.NoError(t, db.First(&changed, "id = ?", aliceSession.ID).Error)
	require.Equal(t, "alice updated session", changed.Title)
}

func TestSessionRepositoryDeleteHonorsUserScope(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	ctx := context.Background()
	aliceSession := createSessionForTest(t, db, 1, "alice")
	bobSession := createSessionForTest(t, db, 1, "bob")

	rows, err := repo.Delete(ctx, 1, "bob", aliceSession.ID)
	require.NoError(t, err)
	require.Zero(t, rows)
	require.EqualValues(t, 1, countActiveSessionsForTest(t, db, aliceSession.ID))

	rows, err = repo.Delete(ctx, 1, "bob", bobSession.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)
	require.Zero(t, countActiveSessionsForTest(t, db, bobSession.ID))
}

func TestSessionRepositoryBatchDeleteHonorsUserScope(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	ctx := context.Background()
	aliceSession := createSessionForTest(t, db, 1, "alice")
	bobSession := createSessionForTest(t, db, 1, "bob")
	legacySession := createSessionForTest(t, db, 1, "")

	rows, err := repo.BatchDelete(ctx, 1, "bob", []string{aliceSession.ID, bobSession.ID, legacySession.ID})
	require.NoError(t, err)
	require.EqualValues(t, 2, rows)
	require.EqualValues(t, 1, countActiveSessionsForTest(t, db, aliceSession.ID))
	require.Zero(t, countActiveSessionsForTest(t, db, bobSession.ID))
	require.Zero(t, countActiveSessionsForTest(t, db, legacySession.ID))
}

func TestSessionRepositoryDeleteAllHonorsUserScope(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	ctx := context.Background()
	aliceSession := createSessionForTest(t, db, 1, "alice")
	bobSession := createSessionForTest(t, db, 1, "bob")
	legacySession := createSessionForTest(t, db, 1, "")
	otherTenantSession := createSessionForTest(t, db, 2, "bob")

	rows, err := repo.DeleteAllByTenantID(ctx, 1, "bob")
	require.NoError(t, err)
	require.EqualValues(t, 2, rows)
	require.EqualValues(t, 1, countActiveSessionsForTest(t, db, aliceSession.ID))
	require.Zero(t, countActiveSessionsForTest(t, db, bobSession.ID))
	require.Zero(t, countActiveSessionsForTest(t, db, legacySession.ID))
	require.EqualValues(t, 1, countActiveSessionsForTest(t, db, otherTenantSession.ID))
}

// im_channel_sessions row for QueryPaged source-filter tests. Mirrors the columns
// the LEFT JOIN projects; kept local to avoid importing internal/im.
type testIMChannelSession struct {
	ID          string `gorm:"primaryKey"`
	SessionID   string
	Platform    string
	ChatID      string
	ThreadID    string
	UserID      string
	AgentID     string
	IMChannelID string `gorm:"column:im_channel_id"`
	TenantID    uint64
	DeletedAt   gorm.DeletedAt
}

func (testIMChannelSession) TableName() string { return "im_channel_sessions" }

func listItemIDsForTest(items []*types.SessionListItem) []string {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return ids
}

func TestSessionRepositoryQueryPagedIncludesFirstUserMessage(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))
	ctx := context.Background()
	session := createSessionForTest(t, db, 1, "alice")
	base := time.Now().Add(-time.Hour)

	messages := []testSessionMessage{
		{ID: "deleted-question", SessionID: session.ID, Role: "user", Content: "deleted", CreatedAt: base, DeletedAt: gorm.DeletedAt{Time: base, Valid: true}},
		{ID: "assistant-1", SessionID: session.ID, Role: "assistant", Content: "answer", CreatedAt: base.Add(time.Second)},
		{ID: "first-question", SessionID: session.ID, Role: "user", Content: "first question", CreatedAt: base.Add(2 * time.Second)},
		{ID: "second-question", SessionID: session.ID, Role: "user", Content: "second question", CreatedAt: base.Add(3 * time.Second)},
	}
	require.NoError(t, db.Create(&messages).Error)

	items, total, err := repo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID: 1,
		UserID:   "alice",
		Page:     1,
		PageSize: 10,
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, "first question", items[0].FirstUserMessage)
}

// A /clear (or session recycling) soft-deletes the IM mapping and starts a fresh
// session. The old session must stay under its IM platform, not leak into "web"
// (which would happen if the source-filter join excluded soft-deleted mappings).
func TestSessionRepositoryQueryPagedKeepsClearedIMSessionsOutOfWeb(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))
	ctx := context.Background()

	web := createSessionForTest(t, db, 1, "alice")     // never bound to IM -> web
	active := createSessionForTest(t, db, 1, "alice")  // active IM mapping
	cleared := createSessionForTest(t, db, 1, "alice") // IM mapping soft-deleted by /clear

	require.NoError(t, db.Create(&testIMChannelSession{
		ID: "m-active", SessionID: active.ID, Platform: "wecom", TenantID: 1,
	}).Error)
	clearedMapping := &testIMChannelSession{
		ID: "m-cleared", SessionID: cleared.ID, Platform: "wecom", TenantID: 1,
	}
	require.NoError(t, db.Create(clearedMapping).Error)
	require.NoError(t, db.Delete(clearedMapping).Error) // soft-delete, as /clear does

	webItems, _, err := repo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID: 1, UserID: "alice", Source: "web", Page: 1, PageSize: 50,
	})
	require.NoError(t, err)
	require.Equal(t, []string{web.ID}, listItemIDsForTest(webItems),
		"web must exclude sessions that ever had an IM mapping, including cleared ones")

	wecomItems, _, err := repo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID: 1, UserID: "alice", Source: "wecom", Page: 1, PageSize: 50,
	})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{active.ID, cleared.ID}, listItemIDsForTest(wecomItems),
		"wecom must include both the active and the cleared IM session")
}

// The "web" source is user chats only; API-key sessions live in the
// admin-only "api" bucket and must never leak into a tenant-wide web listing.
// Legacy tenant-level rows (user_id "") must still show up in web.
func TestSessionRepositoryQueryPagedWebExcludesAPIKeySessions(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))
	ctx := context.Background()

	legacy := createSessionForTest(t, db, 1, "") // legacy tenant web row
	_ = createSessionForTest(t, db, 1, types.SessionOwnerAPITenantKeyPrefix+"1:10")
	_ = createSessionForTest(t, db, 1, types.SessionOwnerAPIExternalUserPrefix+"1:alice")

	items, _, err := repo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID: 1, UserID: "", Source: "web", Page: 1, PageSize: 50,
	})
	require.NoError(t, err)
	require.Equal(t, []string{legacy.ID}, listItemIDsForTest(items),
		"web must keep legacy tenant rows but exclude API-key sessions")
}

func TestSessionRepositoryGetIMPlatform(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))
	ctx := context.Background()

	imSession := createSessionForTest(t, db, 1, "alice")
	require.NoError(t, db.Create(&testIMChannelSession{
		ID: "ics-1", SessionID: imSession.ID, Platform: "feishu",
	}).Error)
	webSession := createSessionForTest(t, db, 1, "alice")

	platform, err := repo.GetIMPlatform(ctx, 1, imSession.ID)
	require.NoError(t, err)
	require.Equal(t, "feishu", platform)

	platform, err = repo.GetIMPlatform(ctx, 1, webSession.ID)
	require.NoError(t, err)
	require.Equal(t, "", platform)

	// Cross-tenant lookup must not leak the mapping.
	platform, err = repo.GetIMPlatform(ctx, 2, imSession.ID)
	require.NoError(t, err)
	require.Equal(t, "", platform)
}

func TestSessionRepositoryQueryPagedAPISourceReturnsAllTenantAPIKeySessions(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))
	ctx := context.Background()

	// API requests without and with external-user identity, plus a web user and
	// cross-tenant API sessions.
	key1 := createSessionForTest(t, db, 1, types.SessionOwnerAPITenantKeyPrefix+"1:10")
	key2 := createSessionForTest(t, db, 1, types.SessionOwnerAPITenantKeyPrefix+"1:20")
	directHeader := createSessionForTest(t, db, 1, types.SessionOwnerAPIExternalUserPrefix+"1:alice")
	signedToken := createSessionForTest(t, db, 1, types.SessionOwnerAPIExternalUserPrefix+"1:bob")
	_ = createSessionForTest(t, db, 1, "alice")
	_ = createSessionForTest(t, db, 2, types.SessionOwnerAPITenantKeyPrefix+"2:30")
	_ = createSessionForTest(t, db, 2, types.SessionOwnerAPIExternalUserPrefix+"2:mallory")

	// The admin view clears UserID, so every API-key session in the tenant is
	// returned regardless of which key created it.
	items, total, err := repo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID: 1, UserID: "", Source: types.SessionSourceAPI, Page: 1, PageSize: 50,
	})
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.ElementsMatch(
		t,
		[]string{key1.ID, key2.ID, directHeader.ID, signedToken.ID},
		listItemIDsForTest(items),
	)
}

// Maintenance sessions (skill install / remove) are real sessions with real
// transcripts, but they are infrastructure, not conversations. They must be
// invisible in every bucket — including the unfiltered listing, which is why
// the exclusion lives in applyBase and not in the "web" source branch.
func TestSessionRepositoryQueryPagedHidesMaintenanceSessions(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))
	ctx := context.Background()

	web := createSessionForTest(t, db, 1, "alice")
	maintenance := createSessionForTest(t, db, 1, "alice")
	require.NoError(t, db.Model(&types.Session{}).Where("id = ?", maintenance.ID).
		Update("description", types.SkillMaintenanceSessionMarker+"install").Error)

	for _, source := range []string{"", "web"} {
		items, total, err := repo.QueryPaged(ctx, &types.SessionListQuery{
			TenantID: 1, UserID: "alice", Source: source, Page: 1, PageSize: 50,
		})
		require.NoError(t, err)
		require.Equal(t, []string{web.ID}, listItemIDsForTest(items),
			"source=%q must not list the maintenance session", source)
		require.EqualValues(t, 1, total,
			"source=%q count must not include the maintenance session", source)
	}
}

// Agent-workspace sessions are a separate surface: chat listings must never
// show them, and the workspace listing must show only them.
func TestSessionRepositoryQueryPagedSeparatesAgentSurface(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))
	ctx := context.Background()

	chat := createSessionForTest(t, db, 1, "alice")
	agent := createSessionForTest(t, db, 1, "alice")
	require.NoError(t, db.Model(&types.Session{}).Where("id = ?", agent.ID).
		Update("surface", types.AgentWorkspaceSurface).Error)

	items, total, err := repo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID: 1, UserID: "alice", Page: 1, PageSize: 50,
	})
	require.NoError(t, err)
	require.Equal(t, []string{chat.ID}, listItemIDsForTest(items))
	require.EqualValues(t, 1, total)

	agentItems, agentTotal, err := repo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID: 1, UserID: "alice", Surface: types.AgentWorkspaceSurface, Page: 1, PageSize: 50,
	})
	require.NoError(t, err)
	require.Equal(t, []string{agent.ID}, listItemIDsForTest(agentItems))
	require.EqualValues(t, 1, agentTotal)

	all, err := repo.GetByTenantID(ctx, 1, "alice")
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.Equal(t, chat.ID, all[0].ID)
}

func TestSessionRepositoryPinTogglePreservesOrderAndUpdatedAt(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	ctx := context.Background()
	require.NoError(t, db.AutoMigrate(&testIMChannelSession{}))

	oldest := createSessionForTest(t, db, 1, "alice")
	middle := createSessionForTest(t, db, 1, "alice")
	newest := createSessionForTest(t, db, 1, "alice")
	base := time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Second)
	require.NoError(t, db.Model(&types.Session{}).Where("id = ?", oldest.ID).UpdateColumn("updated_at", base).Error)
	require.NoError(t, db.Model(&types.Session{}).Where("id = ?", middle.ID).UpdateColumn("updated_at", base.Add(time.Hour)).Error)
	require.NoError(t, db.Model(&types.Session{}).Where("id = ?", newest.ID).UpdateColumn("updated_at", base.Add(2*time.Hour)).Error)

	rows, err := repo.SetPinned(ctx, 1, "alice", oldest.ID, true)
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)

	var pinned types.Session
	require.NoError(t, db.First(&pinned, "id = ?", oldest.ID).Error)
	require.True(t, pinned.IsPinned)
	require.NotNil(t, pinned.PinnedAt)
	require.WithinDuration(t, base, pinned.UpdatedAt, time.Second)

	items, _, err := repo.QueryPaged(ctx, &types.SessionListQuery{TenantID: 1, UserID: "alice", Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, []string{oldest.ID, newest.ID, middle.ID}, listItemIDsForTest(items))

	rows, err = repo.SetPinned(ctx, 1, "alice", oldest.ID, false)
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)

	var unpinned types.Session
	require.NoError(t, db.First(&unpinned, "id = ?", oldest.ID).Error)
	require.False(t, unpinned.IsPinned)
	require.Nil(t, unpinned.PinnedAt)
	require.WithinDuration(t, base, unpinned.UpdatedAt, time.Second)

	items, _, err = repo.QueryPaged(ctx, &types.SessionListQuery{TenantID: 1, UserID: "alice", Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, []string{newest.ID, middle.ID, oldest.ID}, listItemIDsForTest(items))
}

func TestSessionRepositoryMetadataUpdatesDoNotTouchActivity(t *testing.T) {
	repo, db := newSessionRepositoryForTest(t)
	ctx := context.Background()
	session := &types.Session{TenantID: 1, UserID: "alice", Title: "original", Surface: types.AgentWorkspaceSurface}
	require.NoError(t, db.Create(session).Error)
	activity := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Second)
	require.NoError(t, db.Model(&types.Session{}).Where("id = ?", session.ID).UpdateColumn("updated_at", activity).Error)

	rows, err := repo.UpdateAgentWorkspace(ctx, 1, "alice", session.ID, "renamed", "", nil, nil, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)

	var got types.Session
	require.NoError(t, db.First(&got, "id = ?", session.ID).Error)
	require.Equal(t, "renamed", got.Title)
	require.WithinDuration(t, activity, got.UpdatedAt, time.Second)

	rows, err = repo.Update(ctx, &types.Session{ID: session.ID, TenantID: 1, Title: "renamed again"}, "alice")
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)
	require.NoError(t, db.First(&got, "id = ?", session.ID).Error)
	require.WithinDuration(t, activity, got.UpdatedAt, time.Second)

	rows, err = repo.TouchActivity(ctx, 1, "alice", session.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)
	require.NoError(t, db.First(&got, "id = ?", session.ID).Error)
	require.True(t, got.UpdatedAt.After(activity))
}
