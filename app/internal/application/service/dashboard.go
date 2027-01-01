package service

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"gaze/internal/errors"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// dashboardService assembles the personal board: per-day activity counts for the
// calendar and, for a single day, the objects behind those counts. It is read-only
// and never touches another tenant — every query is anchored on the caller's tenant.
type dashboardService struct {
	repo interfaces.DashboardRepository
}

func NewDashboardService(repo interfaces.DashboardRepository) interfaces.DashboardService {
	return &dashboardService{repo: repo}
}

const (
	dashboardDefaultDays = 30
	dashboardMaxDays     = 120
	dashboardTitleRunes  = 80
	// dayDetailLimit caps each module's list in the day drawer. A single owner's
	// busiest day stays well under it; beyond that the payload says so instead of
	// growing without bound.
	dayDetailLimit = 200
)

// GetSnapshot buckets activity per calendar day between req.From and req.To.
// Days with no activity are still emitted so the frontend can render a gap
// (斜纹断档) without recomputing the calendar grid. Jump targets are not part of
// this response — GET /dashboard/day serves them for one day at a time.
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

	win, err := s.loadWindow(ctx, tenantID, start, end, loc)
	if err != nil {
		return nil, err
	}

	// Emit every day in the window, including empty ones.
	ordered := make([]*types.DailyUsage, 0, len(win.days)+1)
	for cursor := start; cursor.Before(end); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		if slot, ok := win.days[key]; ok {
			ordered = append(ordered, slot)
			continue
		}
		ordered = append(ordered, &types.DailyUsage{Date: key})
	}

	return &types.DashboardSnapshot{
		From: start.Format("2006-01-02"),
		To:   end.AddDate(0, 0, -1).Format("2006-01-02"),
		Zone: loc.String(),
		Days: ordered,
	}, nil
}

// GetDayDetail serves one calendar day: the same counts the cell shows, plus the
// objects behind them so every entry in the drawer can be opened.
func (s *dashboardService) GetDayDetail(
	ctx context.Context, req *types.DayRequest,
) (*types.DayDetail, error) {
	tenantID := types.MustTenantIDFromContext(ctx)

	loc, err := dashboardZone(req.Zone)
	if err != nil {
		return nil, err
	}
	date, err := dashboardDay(req.Date, loc, time.Now())
	if err != nil {
		return nil, err
	}
	start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	key := start.Format("2006-01-02")

	win, err := s.loadWindow(ctx, tenantID, start, end, loc)
	if err != nil {
		return nil, err
	}
	stats := types.DailyUsage{Date: key}
	if slot, ok := win.days[key]; ok {
		stats = *slot
	}

	logDetails, err := s.repo.ListReviewLogDetails(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	messageDetails, err := s.repo.ListMessageDetails(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	knowledgeDetails, err := s.repo.ListKnowledgeDetails(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	steps, err := s.repo.ListReadingSteps(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	noteCounts, err := s.repo.ListReadingNoteCounts(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	annotations, err := s.repo.ListReadingAnnotations(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	skillUsages, err := s.repo.ListSkillUsages(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	sessionSources, err := s.repo.ListReviewSessionSources(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	threads := newDayThreadResolver(win, sessionSources)

	return &types.DayDetail{
		Date:      key,
		Zone:      loc.String(),
		Stats:     stats,
		Review:    dayReview(logDetails, win.reviewSessions, key, threads),
		Reading:   dayReadingRuns(win.runs, steps, noteCounts, annotations, threads),
		Knowledge: dayDocuments(knowledgeDetails, win.chunks),
		Chats:     dayConversations(win.sessions, win.messages, messageDetails, threads),
		Skills:    daySkillUsages(skillUsages, threads),
	}, nil
}

// dashboardWindow is one half-open window's raw rows, already bucketed by the
// owner's local day. Both endpoints read the same narrow columns; the day drawer
// adds the heavier detail queries on top.
type dashboardWindow struct {
	days           map[string]*types.DailyUsage
	reviewSessions []*types.ReviewSessionRow
	cards          []*types.ReviewCardRow
	runs           []*types.ReadingRunRow
	docs           []*types.KnowledgeRow
	chunks         []*types.ChunkRow
	sessions       []*types.SessionRow
	messages       []*types.MessageRow
}

func (s *dashboardService) loadWindow(
	ctx context.Context, tenantID uint64, start, end time.Time, loc *time.Location,
) (*dashboardWindow, error) {
	logs, err := s.repo.ListReviewLogs(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	reviewSessions, err := s.repo.ListReviewSessions(ctx, tenantID, start, end)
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
	sessions, err := s.repo.ListSessions(ctx, tenantID, start, end)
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

	win := &dashboardWindow{
		days:           make(map[string]*types.DailyUsage, 64),
		reviewSessions: reviewSessions,
		cards:          cards,
		runs:           runs,
		docs:           docs,
		chunks:         chunks,
		sessions:       sessions,
		messages:       messages,
	}
	day := func(at time.Time) *types.DailyUsage {
		key := at.In(loc).Format("2006-01-02")
		if slot, ok := win.days[key]; ok {
			return slot
		}
		slot := &types.DailyUsage{Date: key}
		win.days[key] = slot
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
	for _, row := range reviewSessions {
		day(row.CreatedAt).Review.Sessions++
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
	for _, row := range sessions {
		slot := day(row.CreatedAt)
		if row.Surface == types.AgentWorkspaceSurface {
			slot.Agent.Sessions++
		} else {
			slot.Chat.Sessions++
		}
	}
	for _, row := range workspaces {
		day(row.CreatedAt).Agent.Workspaces++
	}
	for _, row := range messages {
		// Agent-workbench turns are not Q&A: the board gives them their own lane,
		// so counting them here would double-report one action as both.
		if row.Surface == types.AgentWorkspaceSurface {
			continue
		}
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
	for _, slot := range win.days {
		if slot.Review.Reviewed > 0 {
			r := int(float64(slot.Review.Easy+slot.Review.Remembered) /
				float64(slot.Review.Reviewed) * 100)
			slot.Review.Retention = &r
		}
	}
	return win, nil
}

// dayReview turns the day's graded cards into a jumpable list, plus the sessions
// they were done in.
func dayReview(
	logs []*types.ReviewLogDetailRow, sessions []*types.ReviewSessionRow, date string,
	threads *dayThreadResolver,
) types.DayReviewDetail {
	detail := types.DayReviewDetail{
		Cards:    make([]*types.DayReviewCard, 0, len(logs)),
		Sessions: make([]*types.DashboardItem, 0, len(sessions)),
	}
	for _, row := range logs {
		if len(detail.Cards) >= dayDetailLimit {
			detail.Truncated = true
			break
		}
		thread := threads.review(row.SessionID)
		detail.Cards = append(detail.Cards, &types.DayReviewCard{
			CardID:      row.CardID,
			Question:    dashboardTitle(row.Question),
			GroupID:     row.GroupID,
			Rating:      row.Rating,
			ReviewedAt:  row.ReviewedAt,
			ThreadID:    thread.id,
			ThreadTitle: thread.title,
		})
	}
	for _, row := range sessions {
		status := dashboardItemStatus(row.Status)
		thread := threads.review(row.ID)
		detail.Sessions = append(detail.Sessions, &types.DashboardItem{
			Date: date, Kind: types.DashboardItemReviewSession,
			ID: row.ID, Title: dashboardReviewSessionTitle(row.Mode), Status: status,
			Count: row.Completed, At: row.CreatedAt,
			ThreadID: thread.id, ThreadTitle: thread.title,
		})
	}
	return detail
}

// dashboardItemStatus normalises a stored status into the board's vocabulary: an
// expired review session was interrupted, not failed. Both the day drawer and the
// activity timeline report it this way.
func dashboardItemStatus(status string) string {
	if status == "expired" {
		return "interrupted"
	}
	return status
}

// dayDocuments pairs each ingested document with its parse error and how many
// chunks it produced that day.
func dayDocuments(rows []*types.KnowledgeDetailRow, chunks []*types.ChunkRow) []*types.DayDocument {
	perDoc := make(map[string]int64, len(chunks))
	for _, row := range chunks {
		perDoc[row.KnowledgeID]++
	}
	out := make([]*types.DayDocument, 0, len(rows))
	for _, row := range rows {
		if len(out) >= dayDetailLimit {
			break
		}
		title := dashboardTitle(row.Title)
		out = append(out, &types.DayDocument{
			ID: row.ID, Title: title, KnowledgeBaseID: row.KnowledgeBaseID,
			ParseStatus: row.ParseStatus, ErrorMessage: dashboardTitle(row.ErrorMessage),
			Chunks: perDoc[row.ID], CreatedAt: row.CreatedAt,
			ThreadID: row.ID, ThreadTitle: title,
		})
	}
	return out
}

// dayConversations groups the day's questions by session. A session counts for the
// day it was used in, whether or not it was created that day, so reviving an old
// conversation shows up in the right cell. Agent sessions are listed here too — the
// board counts them in their own lane (ADR 0022), but the drawer's activity flow must
// still be able to trace and open them; Surface tells the two apart.
func dayConversations(
	sessions []*types.SessionRow, messages []*types.MessageRow, details []*types.MessageDetailRow,
	threads *dayThreadResolver,
) []*types.DayConversation {
	byID := make(map[string]*types.DayConversation, len(sessions)+len(messages))
	order := make([]string, 0, len(sessions)+len(messages))
	touch := func(id, surface, title string, at time.Time) *types.DayConversation {
		if id == "" {
			return nil
		}
		if conv, ok := byID[id]; ok {
			if conv.Title == "" {
				conv.Title = dashboardTitle(title)
			}
			if conv.Surface == "" {
				conv.Surface = surface
			}
			if !at.IsZero() && (conv.At.IsZero() || at.Before(conv.At)) {
				conv.At = at
			}
			return conv
		}
		name := dashboardTitle(title)
		if name == "" {
			name = "未命名会话"
		}
		thread := threads.chat(id)
		conv := &types.DayConversation{
			SessionID: id, Title: name, Surface: surface, At: at,
			ThreadID: thread.id, ThreadTitle: thread.title,
			Items: make([]*types.DayQuestion, 0, 4),
		}
		byID[id] = conv
		order = append(order, id)
		return conv
	}
	for _, row := range sessions {
		touch(row.ID, row.Surface, row.Title, row.CreatedAt)
	}
	for _, row := range messages {
		if row.Role != "user" {
			continue
		}
		if conv := touch(row.SessionID, row.Surface, row.Title, row.CreatedAt); conv != nil {
			conv.Questions++
		}
	}
	for _, row := range details {
		// Lookup only: a message never creates a conversation entry, the loops above do.
		conv := byID[row.SessionID]
		if conv == nil || len(conv.Items) >= dayDetailLimit {
			if conv != nil {
				conv.Truncated = true
			}
			continue
		}
		conv.Items = append(conv.Items, &types.DayQuestion{
			MessageID: row.ID, Excerpt: dashboardTitle(row.Content), CreatedAt: row.CreatedAt,
		})
	}
	out := make([]*types.DayConversation, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Questions != out[j].Questions {
			return out[i].Questions > out[j].Questions
		}
		return out[i].Title < out[j].Title
	})
	return out
}

// dayReadingRuns covers every run the day touched: created that day, or worked on
// that day through its steps. Section titles are not stored server-side, so the
// drawer lists section ids and action counts; the workbench resolves the outline.
func dayReadingRuns(
	runs []*types.ReadingRunRow,
	steps []*types.ReadingStepRow,
	notes []*types.ReadingNoteRow,
	annotations []*types.ReadingAnnotationRow,
	threads *dayThreadResolver,
) []*types.DayReadingRun {
	out := make([]*types.DayReadingRun, 0, len(runs)+len(steps))
	byID := make(map[string]*types.DayReadingRun, len(runs)+len(steps))
	touch := func(id, title, status, sessionID string, docIDs []byte, at time.Time) *types.DayReadingRun {
		if id == "" {
			return nil
		}
		if run, ok := byID[id]; ok {
			if !at.IsZero() && (run.At.IsZero() || at.After(run.At)) {
				run.At = at
			}
			return run
		}
		name := dashboardTitle(title)
		if name == "" {
			name = "文档精读"
		}
		thread := threads.run(docIDs, name)
		run := &types.DayReadingRun{
			RunID: id, Title: name, Status: status, SessionID: sessionID, At: at,
			ThreadID: thread.id, ThreadTitle: thread.title,
			Sections:    make([]*types.DayReadingSection, 0, 4),
			Annotations: make([]*types.DayReadingAnnotation, 0, 4),
		}
		byID[id] = run
		out = append(out, run)
		return run
	}
	for _, row := range runs {
		touch(row.ID, row.Title, row.Status, row.SessionID, row.DocumentIDs, row.CreatedAt)
	}

	sectionOrder := make([]string, 0, 16)
	sections := make(map[string]map[string]*types.DayReadingSection, len(runs)+len(steps))
	titlesByRun := make(map[string]map[string]string, len(runs)+len(steps))
	touched := make(map[string]int64, len(steps))
	for _, row := range steps {
		run := touch(row.RunID, row.RunTitle, row.RunStatus, row.RunSessionID, row.DocumentIDs, row.CreatedAt)
		if run == nil {
			continue
		}
		touched[row.RunID]++
		bySection, ok := sections[row.RunID]
		if !ok {
			bySection = make(map[string]*types.DayReadingSection, 4)
			sections[row.RunID] = bySection
		}
		slot, ok := bySection[row.SectionID]
		if !ok {
			titles, loaded := titlesByRun[row.RunID]
			if !loaded {
				titles = readingSectionTitles(row.Plan)
				titlesByRun[row.RunID] = titles
			}
			slot = &types.DayReadingSection{SectionID: row.SectionID, Title: titles[row.SectionID], LastAt: row.CreatedAt}
			bySection[row.SectionID] = slot
			sectionOrder = append(sectionOrder, row.RunID+"\x00"+row.SectionID)
		}
		slot.Actions++
		if row.CreatedAt.After(slot.LastAt) {
			slot.LastAt = row.CreatedAt
		}
	}
	for _, key := range sectionOrder {
		parts := strings.SplitN(key, "\x00", 2)
		if run, ok := byID[parts[0]]; ok {
			run.Sections = append(run.Sections, sections[parts[0]][parts[1]])
		}
	}
	// The drawer counts the steps taken that day, not the run's cumulative
	// counter: a run carried across a week must not report all of it on one day.
	for runID, count := range touched {
		if run, ok := byID[runID]; ok {
			run.Steps = count
		}
	}

	for _, row := range notes {
		run, ok := byID[row.RunID]
		if !ok {
			continue
		}
		switch row.Kind {
		case "questions":
			run.Notes.Questions = row.Count
		case "conclusions":
			run.Notes.Conclusions = row.Count
		case "terms":
			run.Notes.Terms = row.Count
		case "contradictions":
			run.Notes.Contradictions = row.Count
		case "self_tests":
			run.Notes.SelfTests = row.Count
		case "feynman":
			run.Notes.Feynman = row.Count
		case "annotations":
			run.Notes.Annotations = row.Count
		}
	}
	for _, row := range annotations {
		run, ok := byID[row.RunID]
		if !ok {
			continue
		}
		if len(run.Annotations) >= dayDetailLimit {
			run.AnnotationsTruncated = true
			continue
		}
		run.Annotations = append(run.Annotations, &types.DayReadingAnnotation{
			ID: row.ID, RunID: row.RunID, Quote: dashboardTitle(row.Quote),
			Comment: dashboardTitle(row.Comment), KnowledgeID: row.KnowledgeID,
			ChunkID: row.ChunkID, KnowledgeBaseID: row.KnowledgeBaseID,
		})
	}

	// A run created that day keeps its own step count; a run merely worked on that
	// day reports the steps inside the window instead of its lifetime total.
	for _, run := range out {
		if n := touched[run.RunID]; n > run.Steps {
			run.Steps = n
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Steps != out[j].Steps {
			return out[i].Steps > out[j].Steps
		}
		return out[i].Title < out[j].Title
	})
	return out
}

// readingSectionTitles maps plan section ids to their human titles. Old runs
// whose plan is empty or malformed simply keep the id in the drawer.
func readingSectionTitles(raw []byte) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var plan struct {
		Sections []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil
	}
	titles := make(map[string]string, len(plan.Sections))
	for _, section := range plan.Sections {
		if section.ID != "" && strings.TrimSpace(section.Title) != "" {
			titles[section.ID] = dashboardTitle(section.Title)
		}
	}
	return titles
}

func daySkillUsages(rows []*types.SkillUsageRow, threads *dayThreadResolver) []*types.DaySkillUsage {
	byName := make(map[string]*types.DaySkillUsage, len(rows))
	order := make([]string, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.SkillName)
		if name == "" {
			continue
		}
		usage, ok := byName[name]
		if !ok {
			usage = &types.DaySkillUsage{
				SkillName: name,
				Sessions:  make([]string, 0, 2),
				Calls:     make([]*types.DaySkillCall, 0, 2),
			}
			byName[name] = usage
			order = append(order, name)
		}
		usage.Count++
		if len(usage.Calls) < dayDetailLimit {
			thread := threads.chat(row.SessionID)
			usage.Calls = append(usage.Calls, &types.DaySkillCall{
				At: row.CreatedAt, SessionID: row.SessionID,
				ThreadID: thread.id, ThreadTitle: thread.title,
			})
		}
		if row.SessionID != "" && len(usage.Sessions) < 8 {
			seen := false
			for _, existing := range usage.Sessions {
				if existing == row.SessionID {
					seen = true
					break
				}
			}
			if !seen {
				usage.Sessions = append(usage.Sessions, row.SessionID)
			}
		}
	}
	out := make([]*types.DaySkillUsage, 0, len(order))
	for _, name := range order {
		out = append(out, byName[name])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].SkillName < out[j].SkillName
	})
	if len(out) > dayDetailLimit {
		return out[:dayDetailLimit]
	}
	return out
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

// dashboardDay resolves the drawer's date. An empty value means today in loc.
func dashboardDay(value string, loc *time.Location, now time.Time) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return now.In(loc), nil
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, loc)
	if err != nil {
		return time.Time{}, errors.NewBadRequestError("日期格式应为 YYYY-MM-DD: " + value)
	}
	return parsed, nil
}

func dashboardHasReferences(raw []byte) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "[]" && trimmed != "null"
}

func dashboardReviewSessionTitle(mode string) string {
	switch mode {
	case string(types.ReviewSessionModeDaily):
		return "今日队列"
	case string(types.ReviewSessionModeManual):
		return "手动复习"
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
