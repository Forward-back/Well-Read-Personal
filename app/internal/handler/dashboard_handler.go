package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// DashboardHandler serves the personal board (landing page). JWT-only: the
// API-key gate default-denies undeclared routes, so MCP keys cannot read it.
type DashboardHandler struct {
	service interfaces.DashboardService
}

func NewDashboardHandler(service interfaces.DashboardService) *DashboardHandler {
	return &DashboardHandler{service: service}
}

// Daily godoc
// @Summary      首页看板按天聚合
// @Description  按 owner 本地日历天聚合复习、精读、入库、问答与智能体活动，只回计数，明细走 /dashboard/day
// @Tags         看板
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        from query string false "开始日期 YYYY-MM-DD（含）"
// @Param        to query string false "结束日期 YYYY-MM-DD（含）"
// @Param        days query int false "回看天数，默认 30，上限 120"
// @Param        tz query string false "IANA 时区名，例如 Asia/Shanghai"
// @Router       /dashboard/daily [get]
func (h *DashboardHandler) Daily(c *gin.Context) {
	req := &types.DashboardRequest{
		From: c.Query("from"),
		To:   c.Query("to"),
		Zone: c.Query("tz"),
	}
	if raw := c.Query("days"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "days 必须是整数"})
			return
		}
		req.Days = days
	}
	snapshot, err := h.service.GetSnapshot(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": snapshot})
}

// Day godoc
// @Summary      首页看板单日明细
// @Description  返回某一天的活动计数与当天对象：复习卡片与评分、提问正文摘要、精读章节与笔记、文档解析失败原因、技能调用
// @Tags         看板
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        date query string false "日期 YYYY-MM-DD，留空表示当天"
// @Param        tz query string false "IANA 时区名，例如 Asia/Shanghai"
// @Router       /dashboard/day [get]
func (h *DashboardHandler) Day(c *gin.Context) {
	req := &types.DayRequest{
		Date: c.Query("date"),
		Zone: c.Query("tz"),
	}
	detail, err := h.service.GetDayDetail(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": detail})
}
