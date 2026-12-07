package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"gaze/internal/application/repository"
	apperrors "gaze/internal/errors"
	"gaze/internal/types"
)

// SkillUsageStats is the aggregate shown on the skill detail page. The audit
// ledger stores individual turns; only these aggregates leave the server.
type SkillUsageStats struct {
	SkillID     string           `json:"skill_id"`
	Calls30Days int64            `json:"calls_30_days"`
	LastUsedAt  *time.Time       `json:"last_used_at,omitempty"`
	Weeks       []SkillUsageWeek `json:"weeks"`
}

// SkillUsageWeek is one Monday-based bucket of the 12-week trend, oldest first.
type SkillUsageWeek struct {
	WeekStart string `json:"week_start"`
	Count     int64  `json:"count"`
}

const (
	skillUsageTrendWeeks = 12
	skillUsageMonthDays  = 30
)

// SkillUsageService records successful skill-bound Agent turns and reads the
// aggregates for the skill page.
type SkillUsageService struct {
	usages repository.SkillUsageRepository
	skills repository.TenantSkillRepository
	now    func() time.Time
}

// NewSkillUsageService wires the usage ledger and the catalog used to reject
// statistics requests for unknown skills.
func NewSkillUsageService(
	usages repository.SkillUsageRepository,
	skills repository.TenantSkillRepository,
) *SkillUsageService {
	return &SkillUsageService{usages: usages, skills: skills, now: time.Now}
}

// Record appends one successful turn. Empty skill IDs are a no-op so callers
// do not have to branch on sessions without a skill.
func (s *SkillUsageService) Record(
	ctx context.Context,
	tenantID uint64, userID, skillID, sessionID, messageID, modelID string,
) error {
	skillID = strings.TrimSpace(skillID)
	if s == nil || s.usages == nil || skillID == "" {
		return nil
	}
	return s.usages.Record(ctx, &types.AgentSkillUsage{
		ID:        uuid.NewString(),
		TenantID:  tenantID,
		UserID:    userID,
		SkillID:   skillID,
		SessionID: sessionID,
		MessageID: messageID,
		ModelID:   modelID,
		CreatedAt: s.now().UTC(),
	})
}

// GetStats returns the 30-day count, the latest call time and the 12-week
// trend for one skill. Unknown or foreign skills are reported as not found.
func (s *SkillUsageService) GetStats(
	ctx context.Context, tenantID uint64, skillID string,
) (*SkillUsageStats, error) {
	skillID = strings.TrimSpace(skillID)
	if skillID == "" {
		return nil, apperrors.NewValidationError("缺少技能 ID")
	}
	catalog, err := s.skills.GetCatalog(ctx, tenantID, skillID)
	if err != nil {
		return nil, err
	}
	if catalog == nil {
		return nil, apperrors.NewNotFoundError("技能不存在")
	}

	now := s.now().UTC()
	currentWeek := startOfSkillUsageWeek(now)
	firstWeek := currentWeek.AddDate(0, 0, -7*(skillUsageTrendWeeks-1))
	rows, err := s.usages.ListSince(ctx, tenantID, skillID, firstWeek)
	if err != nil {
		return nil, err
	}
	latest, err := s.usages.Latest(ctx, tenantID, skillID)
	if err != nil {
		return nil, err
	}

	stats := &SkillUsageStats{
		SkillID: skillID,
		Weeks:   make([]SkillUsageWeek, 0, skillUsageTrendWeeks),
	}
	if latest != nil {
		lastUsed := latest.CreatedAt.UTC()
		stats.LastUsedAt = &lastUsed
	}
	monthStart := now.AddDate(0, 0, -skillUsageMonthDays)
	counts := make(map[time.Time]int64, skillUsageTrendWeeks)
	for _, row := range rows {
		if row == nil {
			continue
		}
		created := row.CreatedAt.UTC()
		if !created.Before(monthStart) {
			stats.Calls30Days++
		}
		counts[startOfSkillUsageWeek(created)]++
	}
	for week := firstWeek; !week.After(currentWeek); week = week.AddDate(0, 0, 7) {
		stats.Weeks = append(stats.Weeks, SkillUsageWeek{
			WeekStart: week.Format("2006-01-02"),
			Count:     counts[week],
		})
	}
	return stats, nil
}

// startOfSkillUsageWeek returns Monday 00:00 UTC of the week containing t.
func startOfSkillUsageWeek(t time.Time) time.Time {
	t = t.UTC()
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return day.AddDate(0, 0, -(weekday - 1))
}
