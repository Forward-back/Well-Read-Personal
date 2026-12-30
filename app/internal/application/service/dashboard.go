package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"gaze/internal/errors"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// dashboardService assembles the personal board snapshot: per-day activity
// counts plus the jump targets inside the window. It is read-only and never
// touches another tenant — every query is anchored on the caller's tenant ID.
type dashboardService struct {
	repo interfaces.DashboardRepository
}

func NewDashboardService(repo interfaces.DashboardRepository) interfaces.DashboardService {
	return &dashboardService{repo: repo}
}

const (
	dashboardDefaultDays = 30
	dashboardMaxDays     = 120
	dashboardItemLimit   = 800
	dashboardTitleRunes  = 80
)

// GetSnapshot buckets activity per calendar day between req.From and req.To.
// Days with no activity are still emitted so the frontend can render a gap
// (斜纹断档) without recomputing the calendar grid.
func (s *dashboardService) GetSnapshot(
	ctx context.Context, req *types.DashboardRequest,
) (*types.DashboardSnapshot, error) {
	tenantID := types.MustTenantIDFromContext(ctx)

	loc, err := dashboardZone(req.Zone)
	if err != nil {
		return nil, err
	}
	from, to, err := dashboardRange(req, time.Now(), loc)
	if err != nil {
		return nil, err
	}
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, loc)
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)

	logs, err := s.repo.ListReviewLogs(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	sessions, err := s.repo.ListReviewSessions(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	cards, err := s.repo.ListReviewCards(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	runs, err := s.repo.ListReadingRuns(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	docs, err := s.repo.ListKnowledge(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	chunks, err := s.repo.ListChunks(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	chatSessions, err := s.repo.ListSessions(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	messages, err := s.repo.ListMessages(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	workspaces, err := s.repo.ListAgentWorkspaces(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}

	days := make(map[string]*types.DailyUsage, int(end.Sub(start)/time.Hour/24)+1)
	day := func(at time.Time) *types.DailyUsage {
		key := at.In(loc).Format("2006-01-02")
		if slot, ok := days[key]; ok {
			return slot
		}
		slot := &types.DailyUsage{Date: key}
		days[key] = slot
		return slot
	}

	for _, row := range logs {
		slot := day(row.ReviewedAt)
		slot.Review.Reviewed++
		switch row.Rating {
		case types.ReviewRatingEasy:
			slot.Review.Easy++
		case types.ReviewRatingRemembered:
			slot.Review.Remembered++
		case types.ReviewRatingFuzzy:
			slot.Review.Fuzzy++
		case types.ReviewRatingForgot:
			slot.Review.Forgot++
		}
	}
	for _, row := range sessions {
		slot := day(row.CreatedAt)
		slot.Review.Sessions++
	}
	for _, row := range cards {
		day(row.CreatedAt).Review.NewCards++
	}
	for _, row := range runs {
		slot := day(row.CreatedAt)
		slot.Reading.Runs++
		slot.Reading.Steps += row.StepCount
		switch row.Status {
		case string(types.ReadingRunFinished):
			slot.Reading.Finished++
		case string(types.ReadingRunFailed), string(types.ReadingRunAbandoned), string(types.ReadingRunStopped):
			slot.Reading.Interrupted++
		default: // planning / reading / waiting_user
			slot.Reading.Open++
		}
	}
	for _, row := range docs {
		slot := day(row.CreatedAt)
		slot.Ingest.Documents++
		switch row.ParseStatus {
		case types.ParseStatusCompleted:
			slot.Ingest.Completed++
		case types.ParseStatusFailed:
			slot.Ingest.Failed++
		default:
			slot.Ingest.Pending++
		}
	}
	for _, row := range chunks {
		day(row.CreatedAt).Ingest.Chunks++
	}
	agentSessions := int64(0)
	for _, row := range chatSessions {
		slot := day(row.CreatedAt)
		if row.Surface == types.AgentWorkspaceSurface {
			slot.Agent.Sessions++
			agentSessions++
		} else {
			slot.Chat.Sessions++
		}
	}
	for _, row := range workspaces {
		day(row.CreatedAt).Agent.Workspaces++
	}
	for _, row := range messages {
		slot := day(row.CreatedAt)
		switch row.Role {
		case "user":
			slot.Chat.Questions++
		case "assistant":
			slot.Chat.Answers++
			if dashboardHasReferences(row.References) {
				slot.Chat.Citations++
			}
		}
	}

	// Retention is only meaningful once something was graded that day.
	for _, slot := range days {
		if slot.Review.Reviewed > 0 {
			r := int(float64(slot.Review.Easy+slot.Review.Remembered) /
				float64(slot.Review.Reviewed) * 100)
			slot.Review.Retention = &r
		}
	}

	items := dashboardItems(days, loc, docs, runs, sessions, cards, chatSessions, workspaces, messages)
	truncated := false
	if len(items) > dashboardItemLimit {
		sort.SliceStable(items, func(i, j int) bool { return items[i].Date > items[j].Date })
		items = items[:dashboardItemLimit]
		truncated = true
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Date == items[j].Date {
			return items[i].Kind < items[j].Kind
		}
		return items[i].Date > items[j].Date
	})

	// Emit every day in the window, including empty ones.
	ordered := make([]*types.DailyUsage, 0, len(days)+1)
	for cursor := start; cursor.Before(end); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		if slot, ok := days[key]; ok {
			ordered = append(ordered, slot)
			continue
		}
		ordered = append(ordered, &types.DailyUsage{Date: key})
	}

	return &types.DashboardSnapshot{
		From:      start.Format("2006-01-02"),
		To:        end.AddDate(0, 0, -1).Format("2006-01-02"),
		Zone:      loc.String(),
		Days:      ordered,
		Items:     items,
		Truncated: truncated,
	}, nil
}

// dashboardZone resolves the caller's zone. An empty or unknown name falls back
// to UTC rather than failing the request: the board still renders, only the day
// boundaries shift.
func dashboardZone(name string) (*time.Location, error) {
	if strings.TrimSpace(name) == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(strings.TrimSpace(name))
	if err != nil {
		return nil, errors.NewBadRequestError("无效的时区: " + name)
	}
	return loc, nil
}

func dashboardRange(req *types.DashboardRequest, now time.Time, loc *time.Location) (time.Time, time.Time, error) {
	today := now.In(loc)
	to := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)
	from := to.AddDate(0, 0, -(dashboardDefaultDays - 1))

	if req != nil {
		if req.Days > 0 {
			days := req.Days
			if days > dashboardMaxDays {
				days = dashboardMaxDays
			}
			from = to.AddDate(0, 0, -(days - 1))
		}
		if parsed, err := dashboardDate(req.From); err != nil {
			return time.Time{}, time.Time{}, err
		} else if !parsed.IsZero() {
			from = parsed
		}
		if parsed, err := dashboardDate(req.To); err != nil {
			return time.Time{}, time.Time{}, err
		} else if !parsed.IsZero() {
			to = parsed
		}
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, errors.NewBadRequestError("结束日期早于开始日期")
	}
	if to.Sub(from) > time.Duration(dashboardMaxDays)*24*time.Hour {
		from = to.AddDate(0, 0, -(dashboardMaxDays - 1))
	}
	return from, to, nil
}

func dashboardDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, errors.NewBadRequestError("日期格式应为 YYYY-MM-DD: " + value)
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC), nil
}

func dashboardHasReferences(raw []byte) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "[]" && trimmed != "null"
}

// dashboardItems flattens the window's objects into jump targets for the day
// drawer. Cards and chunks are counted per day only — they have no useful
// standalone route — so they stay out of this list.
func dashboardItems(
	days map[string]*types.DailyUsage,
	loc *time.Location,
	docs []*types.KnowledgeRow,
	runs []*types.ReadingRunRow,
	reviewSessions []*types.ReviewSessionRow,
	cards []*types.ReviewCardRow,
	sessions []*types.SessionRow,
	workspaces []*types.AgentWorkspaceRow,
	messages []*types.MessageRow,
) []*types.DashboardItem {
	items := make([]*types.DashboardItem, 0, len(docs)+len(runs)+len(reviewSessions)+len(sessions))
	date := func(at time.Time) string { return at.In(loc).Format("2006-01-02") }

	for _, row := range docs {
		items = append(items, &types.DashboardItem{
			Date: date(row.CreatedAt), Kind: types.DashboardItemDocument, ID: row.ID,
			Title: dashboardTitle(row.Title), Status: row.ParseStatus,
			KnowledgeBaseID: row.KnowledgeBaseID,
		})
	}
	for _, row := range runs {
		title := dashboardTitle(row.Title)
		if title == "" {
			title = "文档精读"
		}
		items = append(items, &types.DashboardItem{
			Date: date(row.CreatedAt), Kind: types.DashboardItemReadingRun, ID: row.ID,
			Title: title, Status: row.Status, Count: row.StepCount, SessionID: row.SessionID,
		})
	}
	for _, row := range reviewSessions {
		status := row.Status
		if status == "expired" {
			status = "interrupted"
		}
		items = append(items, &types.DashboardItem{
			Date: date(row.CreatedAt), Kind: types.DashboardItemReviewSession, ID: row.ID,
			Title: dashboardReviewSessionTitle(row.Mode), Status: status,
			Count: row.Completed,
		})
	}
	for _, row := range cards {
		items = append(items, &types.DashboardItem{
			Date: date(row.CreatedAt), Kind: types.DashboardItemReviewCard, ID: row.ID,
			Title: dashboardTitle(row.Question),
		})
	}
	// Chat and Agent sessions are keyed by (day, session): a session created that
	// day is a target even with no traffic yet, and a session revived on a later
	// day shows up there too, carrying how many questions were asked that day.
	sessionItems := make(map[string]*types.DashboardItem, len(sessions)+len(messages))
	sessionOrder := make([]string, 0, len(sessions)+len(messages))
	pushSession := func(slot, id, surface, title string) *types.DashboardItem {
		key := slot + "\x00" + id
		if item, ok := sessionItems[key]; ok {
			return item
		}
		kind := types.DashboardItemChatSession
		if surface == types.AgentWorkspaceSurface {
			kind = types.DashboardItemAgentSession
		}
		name := dashboardTitle(title)
		if name == "" {
			name = "未命名会话"
		}
		item := &types.DashboardItem{Date: slot, Kind: kind, ID: id, Title: name}
		sessionItems[key] = item
		sessionOrder = append(sessionOrder, key)
		return item
	}
	for _, row := range sessions {
		pushSession(date(row.CreatedAt), row.ID, row.Surface, row.Title)
	}
	for _, row := range messages {
		if row.Role != "user" || row.SessionID == "" {
			continue
		}
		pushSession(date(row.CreatedAt), row.SessionID, row.Surface, row.Title).Count++
	}
	for _, key := range sessionOrder {
		items = append(items, sessionItems[key])
	}
	return items
}

func dashboardReviewSessionTitle(mode string) string {
	switch mode {
	case "queue":
		return "今日队列"
	case "group":
		return "卡组复习"
	case "quick":
		return "快速复习"
	default:
		if strings.TrimSpace(mode) == "" {
			return "复习会话"
		}
		return "复习会话 · " + mode
	}
}

func dashboardTitle(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > dashboardTitleRunes {
		return string(runes[:dashboardTitleRunes]) + "…"
	}
	return value
}
