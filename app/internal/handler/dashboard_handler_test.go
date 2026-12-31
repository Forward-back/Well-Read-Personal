package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gaze/internal/errors"
	"gaze/internal/types"
)

type stubDashboardService struct {
	snapshot *types.DashboardSnapshot
	req      *types.DashboardRequest
	detail   *types.DayDetail
	dayReq   *types.DayRequest
	timeline *types.TimelineSnapshot
	tlReq    *types.TimelineRequest
	children *types.TimelineChildren
	childReq *types.TimelineNodeRequest
	err      error
}

func (s *stubDashboardService) GetSnapshot(
	_ context.Context, req *types.DashboardRequest,
) (*types.DashboardSnapshot, error) {
	s.req = req
	if s.err != nil {
		return nil, s.err
	}
	return s.snapshot, nil
}

func (s *stubDashboardService) GetDayDetail(
	_ context.Context, req *types.DayRequest,
) (*types.DayDetail, error) {
	s.dayReq = req
	if s.err != nil {
		return nil, s.err
	}
	return s.detail, nil
}

func (s *stubDashboardService) GetTimeline(
	_ context.Context, req *types.TimelineRequest,
) (*types.TimelineSnapshot, error) {
	s.tlReq = req
	if s.err != nil {
		return nil, s.err
	}
	return s.timeline, nil
}

func (s *stubDashboardService) GetTimelineChildren(
	_ context.Context, req *types.TimelineNodeRequest,
) (*types.TimelineChildren, error) {
	s.childReq = req
	if s.err != nil {
		return nil, s.err
	}
	return s.children, nil
}

func TestDashboardHandlerDaily(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(
		http.MethodGet, "/api/v1/dashboard/daily?days=45&tz=Asia/Shanghai&from=2026-12-01", nil,
	)
	h := NewDashboardHandler(&stubDashboardService{snapshot: &types.DashboardSnapshot{
		From: "2026-11-16", To: "2026-12-30", Zone: "Asia/Shanghai",
		Days: []*types.DailyUsage{{Date: "2026-12-30"}},
	}})

	h.Daily(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Success bool                    `json:"success"`
		Data    types.DashboardSnapshot `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.True(t, body.Success)
	require.Len(t, body.Data.Days, 1)
	assert.Equal(t, "2026-12-30", body.Data.Days[0].Date)

	stub := h.service.(*stubDashboardService)
	assert.Equal(t, 45, stub.req.Days)
	assert.Equal(t, "Asia/Shanghai", stub.req.Zone)
	assert.Equal(t, "2026-12-01", stub.req.From)
}

func TestDashboardHandlerDailyRejectsNonNumericDays(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/daily?days=two", nil)
	h := NewDashboardHandler(&stubDashboardService{})

	h.Daily(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Nil(t, h.service.(*stubDashboardService).req)
}

func TestDashboardHandlerDailyPropagatesServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/daily", nil)
	h := NewDashboardHandler(&stubDashboardService{
		err: errors.NewBadRequestError("无效的时区: Mars/Olympus"),
	})

	h.Daily(c)

	// App errors are rendered by the central error middleware, so the handler
	// only records them on the context.
	require.Len(t, c.Errors, 1)
	assert.Contains(t, c.Errors[0].Error(), "无效的时区")
}

func TestDashboardHandlerDay(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(
		http.MethodGet, "/api/v1/dashboard/day?date=2026-12-21&tz=Asia/Shanghai", nil,
	)
	h := NewDashboardHandler(&stubDashboardService{detail: &types.DayDetail{
		Date: "2026-12-21", Zone: "Asia/Shanghai",
		Chats: []*types.DayConversation{{SessionID: "s-1", Title: "退款问答", Questions: 60}},
	}})

	h.Day(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Success bool            `json:"success"`
		Data    types.DayDetail `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.True(t, body.Success)
	require.Len(t, body.Data.Chats, 1)
	assert.Equal(t, int64(60), body.Data.Chats[0].Questions)

	stub := h.service.(*stubDashboardService)
	assert.Equal(t, "2026-12-21", stub.dayReq.Date)
	assert.Equal(t, "Asia/Shanghai", stub.dayReq.Zone)
}

func TestDashboardHandlerDayPropagatesServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/day?date=bad", nil)
	h := NewDashboardHandler(&stubDashboardService{
		err: errors.NewBadRequestError("日期格式应为 YYYY-MM-DD: bad"),
	})

	h.Day(c)

	require.Len(t, c.Errors, 1)
	assert.Contains(t, c.Errors[0].Error(), "日期格式应为")
}

func TestDashboardHandlerTimeline(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(
		http.MethodGet, "/api/v1/dashboard/timeline?days=14&tz=Asia/Shanghai", nil,
	)
	h := NewDashboardHandler(&stubDashboardService{timeline: &types.TimelineSnapshot{
		From: "2026-12-18", To: "2026-12-31", Zone: "Asia/Shanghai",
		Nodes: []*types.TimelineNode{{
			ID: "review_session:s-1", Kind: types.TimelineKindReviewSession,
			Module: types.TimelineModuleReview, Title: "混合模式", Count: 12,
		}},
	}})

	h.Timeline(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Success bool                  `json:"success"`
		Data    types.TimelineSnapshot `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.True(t, body.Success)
	require.Len(t, body.Data.Nodes, 1)
	assert.Equal(t, "review_session:s-1", body.Data.Nodes[0].ID)
	assert.Equal(t, int64(12), body.Data.Nodes[0].Count)

	stub := h.service.(*stubDashboardService)
	assert.Equal(t, 14, stub.tlReq.Days)
	assert.Equal(t, "Asia/Shanghai", stub.tlReq.Zone)
}

func TestDashboardHandlerTimelineRejectsNonNumericDays(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/timeline?days=two", nil)
	h := NewDashboardHandler(&stubDashboardService{})

	h.Timeline(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Nil(t, h.service.(*stubDashboardService).tlReq)
}

func TestDashboardHandlerTimelineNode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet,
		"/api/v1/dashboard/timeline/node?id=document%3Ak-1&tz=UTC", nil)
	h := NewDashboardHandler(&stubDashboardService{children: &types.TimelineChildren{
		ID: "document:k-1", Kind: types.TimelineKindDocument,
		Items: []*types.TimelineNode{{ID: "chunk:document:k-1/0/c-1", Kind: types.TimelineKindChunk}},
	}})

	h.TimelineNode(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data types.TimelineChildren `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Data.Items, 1)
	assert.Equal(t, types.TimelineKindChunk, body.Data.Items[0].Kind)

	stub := h.service.(*stubDashboardService)
	assert.Equal(t, "document:k-1", stub.childReq.ID)
	assert.Equal(t, "UTC", stub.childReq.Zone)
}

func TestDashboardHandlerTimelineNodePropagatesServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/timeline/node?id=bogus", nil)
	h := NewDashboardHandler(&stubDashboardService{
		err: errors.NewBadRequestError("无效的时间线节点"),
	})

	h.TimelineNode(c)

	require.Len(t, c.Errors, 1)
	assert.Contains(t, c.Errors[0].Error(), "无效的时间线节点")
	assert.Equal(t, http.StatusOK, w.Code)
}
