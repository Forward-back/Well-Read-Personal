package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"gaze/internal/errors"
	"gaze/internal/types"
)

// The activity timeline (首页活动图谱) lists objects, not clicks: a review session,
// a reading run, a document, a chat/Agent session, a skill usage. Sub-events such as
// graded cards, run steps, chunks and questions are loaded only when a row is
// expanded, through GetTimelineChildren. Everything here is read-only and anchored
// on the caller's tenant.

const (
	// timelineMaxNodes bounds one timeline response. Thirty days of a single owner's
	// activity stays far below it; the cap exists so a pathological window cannot
	// grow the payload without limit.
	timelineMaxNodes = 400
	// timelineChildLimit bounds the sub-events of one expanded object.
	timelineChildLimit = 60
	// timelineNodeSep separates the kind from the object id inside a node ID. Kinds
	// contain no colon and uuids contain none, so the split is unambiguous.
	timelineNodeSep = ":"
)

// GetTimeline serves GET /dashboard/timeline. Days counts calendar days back from
// today in the caller's zone, defaulting and capped exactly like the calendar.
func (s *dashboardService) GetTimeline(
	ctx context.Context, req *types.TimelineRequest,
) (*types.TimelineSnapshot, error) {
	tenantID := types.MustTenantIDFromContext(ctx)

	loc, err := dashboardZone(req.Zone)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	days := req.Days
	if days <= 0 {
		days = dashboardDefaultDays
	}
	if days > dashboardMaxDays {
		days = dashboardMaxDays
	}
	start := today.AddDate(0, 0, -(days - 1))
	end := today.AddDate(0, 0, 1)

	// The object-level rows are the same narrow window read the calendar and the day
	// drawer already use, so this endpoint adds no new heavy query.
	win, err := s.loadWindow(ctx, tenantID, start, end, loc)
	if err != nil {
		return nil, err
	}
	skillUsages, err := s.repo.ListSkillUsages(ctx, tenantID, start, end)
	if err != nil {
		return nil, err
	}

	nodes := timelineNodes(win, skillUsages, loc)
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].At.After(nodes[j].At) })

	truncated := false
	if len(nodes) > timelineMaxNodes {
		nodes = nodes[:timelineMaxNodes]
		truncated = true
	}
	return &types.TimelineSnapshot{
		From:      start.Format("2006-01-02"),
		To:        today.Format("2006-01-02"),
		Zone:      loc.String(),
		Nodes:     nodes,
		Truncated: truncated,
	}, nil
}

// timelineNodes turns one window's raw rows into object-level nodes. Parent links are
// only set when the parent object itself falls inside the window; a node whose parent
// fell out of range is a chain root instead, so the page never renders a dangling edge.
func timelineNodes(win *dashboardWindow, skillUsages []*types.SkillUsageRow, loc *time.Location) []*types.TimelineNode {
	nodes := make([]*types.TimelineNode, 0,
		len(win.reviewSessions)+len(win.runs)+len(win.docs)+len(win.sessions)+len(skillUsages))

	for _, row := range win.reviewSessions {
		nodes = append(nodes, timelineNode(types.TimelineKindReviewSession, types.TimelineModuleReview,
			row.ID, dashboardReviewSessionTitle(row.Mode), "", dashboardItemStatus(row.Status), row.CreatedAt, loc,
			row.Completed, "", ""))
	}
	for _, row := range win.runs {
		nodes = append(nodes, timelineNode(types.TimelineKindReadingRun, types.TimelineModuleReading,
			row.ID, dashboardTitle(row.Title), "", row.Status, row.CreatedAt, loc,
			row.StepCount, "", row.SessionID))
	}
	chunksByDoc := make(map[string]int64, len(win.chunks))
	for _, row := range win.chunks {
		chunksByDoc[row.KnowledgeID]++
	}
	for _, row := range win.docs {
		nodes = append(nodes, timelineNode(types.TimelineKindDocument, types.TimelineModuleIngest,
			row.ID, dashboardTitle(row.Title), "", row.ParseStatus, row.CreatedAt, loc,
			chunksByDoc[row.ID], row.KnowledgeBaseID, ""))
	}
	questionsBySession := make(map[string]int64, len(win.messages))
	for _, row := range win.messages {
		if row.Role == "user" {
			questionsBySession[row.SessionID]++
		}
	}
	agentSession := make(map[string]bool, len(win.sessions))
	for _, row := range win.sessions {
		kind := types.TimelineKindChatSession
		module := types.TimelineModuleChat
		if row.Surface == types.AgentWorkspaceSurface {
			kind, module = types.TimelineKindAgentSession, types.TimelineModuleAgent
			agentSession[row.ID] = true
		}
		nodes = append(nodes, timelineNode(kind, module, row.ID, dashboardTitle(row.Title),
			"", "", row.CreatedAt, loc, questionsBySession[row.ID], "", row.ID))
	}
	// A skill usage is a sub-event of the Agent session that loaded it; without that
	// session in range it stands on its own.
	for _, row := range skillUsages {
		parent := ""
		if agentSession[row.SessionID] {
			parent = timelineNodeID(types.TimelineKindAgentSession, row.SessionID)
		}
		node := timelineNode(types.TimelineKindSkillUsage, types.TimelineModuleSkill,
			row.SessionID+"#"+row.SkillName, row.SkillName, "", "", row.CreatedAt, loc,
			1, "", row.SessionID)
		node.ParentID = parent
		nodes = append(nodes, node)
	}
	return nodes
}

// timelineNode builds one node. Sub carries an enum value (rating, step action, chunk
// type) that the frontend localises, never prose.
func timelineNode(kind, module, id, title, sub, status string, at time.Time, loc *time.Location,
	count int64, knowledgeBaseID, sessionID string) *types.TimelineNode {
	return &types.TimelineNode{
		ID:              timelineNodeID(kind, id),
		Kind:            kind,
		Module:          module,
		Title:           title,
		Sub:             sub,
		Status:          status,
		At:              at,
		Date:            at.In(loc).Format("2006-01-02"),
		Count:           count,
		KnowledgeBaseID: knowledgeBaseID,
		SessionID:       sessionID,
	}
}

func timelineNodeID(kind, id string) string {
	return kind + timelineNodeSep + id
}

func splitTimelineNodeID(value string) (string, string, bool) {
	kind, id, found := strings.Cut(strings.TrimSpace(value), timelineNodeSep)
	if !found || kind == "" || id == "" {
		return "", "", false
	}
	return kind, id, true
}

// GetTimelineChildren serves GET /dashboard/timeline/node: the sub-events behind one
// object node, queried only when the row is expanded. The node type is read back from
// the ID, so a client can only ask for children of a node it was actually given.
func (s *dashboardService) GetTimelineChildren(
	ctx context.Context, req *types.TimelineNodeRequest,
) (*types.TimelineChildren, error) {
	tenantID := types.MustTenantIDFromContext(ctx)

	loc, err := dashboardZone(req.Zone)
	if err != nil {
		return nil, err
	}
	kind, id, ok := splitTimelineNodeID(req.ID)
	if !ok {
		return nil, errors.NewBadRequestError("无效的时间线节点")
	}
	parent := timelineNodeID(kind, id)

	switch kind {
	case types.TimelineKindReviewSession:
		rows, err := s.repo.ListReviewLogsBySession(ctx, tenantID, id, timelineChildLimit)
		if err != nil {
			return nil, err
		}
		items := make([]*types.TimelineNode, 0, len(rows))
		for i, row := range rows {
			node := timelineNode(types.TimelineKindReviewCard, types.TimelineModuleReview,
				timelineChildKey(id, i, row.CardID), dashboardTitle(row.Question), row.Rating,
				"", row.ReviewedAt, loc, 0, "", row.SessionID)
			node.ParentID = parent
			items = append(items, node)
		}
		return timelineChildren(parent, kind, items), nil

	case types.TimelineKindReadingRun:
		rows, err := s.repo.ListReadingStepsByRun(ctx, tenantID, id, timelineChildLimit)
		if err != nil {
			return nil, err
		}
		items := make([]*types.TimelineNode, 0, len(rows))
		for i, row := range rows {
			node := timelineNode(types.TimelineKindReadingStep, types.TimelineModuleReading,
				timelineChildKey(id, i, row.SectionID), dashboardTitle(row.RunTitle), row.Action,
				row.RunStatus, row.CreatedAt, loc, 0, "", row.RunSessionID)
			node.ParentID = parent
			items = append(items, node)
		}
		return timelineChildren(parent, kind, items), nil

	case types.TimelineKindDocument:
		rows, err := s.repo.ListChunksByKnowledge(ctx, tenantID, id, timelineChildLimit)
		if err != nil {
			return nil, err
		}
		items := make([]*types.TimelineNode, 0, len(rows))
		for i, row := range rows {
			status := ""
			if !row.Enabled {
				status = "disabled"
			}
			node := timelineNode(types.TimelineKindChunk, types.TimelineModuleIngest,
				timelineChildKey(id, i, row.ID), dashboardTitle(row.Excerpt), row.ChunkType,
				status, row.CreatedAt, loc, row.Index, "", "")
			node.ParentID = parent
			items = append(items, node)
		}
		return timelineChildren(parent, kind, items), nil

	case types.TimelineKindChatSession, types.TimelineKindAgentSession:
		rows, err := s.repo.ListMessageDetailsBySession(ctx, tenantID, id, timelineChildLimit)
		if err != nil {
			return nil, err
		}
		module := types.TimelineModuleChat
		if kind == types.TimelineKindAgentSession {
			module = types.TimelineModuleAgent
		}
		items := make([]*types.TimelineNode, 0, len(rows))
		for _, row := range rows {
			node := timelineNode(types.TimelineKindQuestion, module, row.ID,
				dashboardTitle(row.Content), "", "", row.CreatedAt, loc, 0, "", row.SessionID)
			node.ParentID = parent
			items = append(items, node)
		}
		return timelineChildren(parent, kind, items), nil

	default:
		return nil, errors.NewBadRequestError("该节点没有下级事件")
	}
}

// timelineChildKey makes an expandable child addressable even when the underlying row
// has no id of its own (run steps) or repeats one (the same card graded twice).
func timelineChildKey(parentID string, index int, rawID string) string {
	return fmt.Sprintf("%s/%d/%s", parentID, index, rawID)
}

func timelineChildren(parent, kind string, items []*types.TimelineNode) *types.TimelineChildren {
	return &types.TimelineChildren{
		ID:        parent,
		Kind:      kind,
		Items:     items,
		Truncated: len(items) >= timelineChildLimit,
	}
}
