package service

import (
	"context"
	"testing"
	"time"

	"gaze/internal/application/repository"
	"gaze/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newSkillUsageTestService(t *testing.T, now time.Time) (*SkillUsageService, repository.SkillUsageRepository) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.TenantSkillCatalogEntity{}, &types.AgentSkillUsage{}))
	skills := repository.NewTenantSkillRepository(db)
	usages := repository.NewSkillUsageRepository(db)
	require.NoError(t, skills.CreateCatalog(context.Background(), &types.TenantSkillCatalogEntity{
		ID: "cat-1", TenantID: 7, Name: "pdf", Description: "extract", Enabled: true,
	}))
	svc := NewSkillUsageService(usages, skills)
	svc.now = func() time.Time { return now }
	return svc, usages
}

func TestSkillUsageStatsCountsAndBuckets(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) // Saturday, week starts 2026-11-30.
	svc, usages := newSkillUsageTestService(t, now)

	rows := []*types.AgentSkillUsage{
		{ID: "u1", TenantID: 7, SkillID: "cat-1", CreatedAt: now.AddDate(0, 0, -1)},
		{ID: "u2", TenantID: 7, SkillID: "cat-1", CreatedAt: now.AddDate(0, 0, -10)},
		{ID: "u3", TenantID: 7, SkillID: "cat-1", CreatedAt: now.AddDate(0, 0, -100)},
		{ID: "other", TenantID: 7, SkillID: "cat-2", CreatedAt: now},
	}
	for _, row := range rows {
		require.NoError(t, usages.Record(ctx, row))
	}

	stats, err := svc.GetStats(ctx, 7, "cat-1")
	require.NoError(t, err)
	require.Equal(t, "cat-1", stats.SkillID)
	require.EqualValues(t, 2, stats.Calls30Days)
	require.Len(t, stats.Weeks, 12)
	// 11-30 is the current week, 11-24 the previous one (u2 at now-10d = 11-25).
	require.Equal(t, "2026-11-30", stats.Weeks[11].WeekStart)
	require.EqualValues(t, 1, stats.Weeks[11].Count)
	require.Equal(t, "2026-11-23", stats.Weeks[10].WeekStart)
	require.EqualValues(t, 1, stats.Weeks[10].Count)
	require.NotNil(t, stats.LastUsedAt)
	require.True(t, stats.LastUsedAt.Equal(now.AddDate(0, 0, -1)))
}

func TestSkillUsageStatsUnknownSkillIsNotFound(t *testing.T) {
	svc, _ := newSkillUsageTestService(t, time.Now().UTC())
	_, err := svc.GetStats(context.Background(), 7, "missing")
	require.Error(t, err)
	require.Contains(t, err.Error(), "技能不存在")
}

func TestSkillUsageRecordIgnoresEmptySkill(t *testing.T) {
	svc, usages := newSkillUsageTestService(t, time.Now().UTC())
	require.NoError(t, svc.Record(context.Background(), 7, "user", "", "session", "message", "model"))
	high, err := usages.Latest(context.Background(), 7, "")
	require.NoError(t, err)
	require.Nil(t, high)
}
