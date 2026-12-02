package session

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gaze/internal/types"
	secutils "gaze/internal/utils"
)

// ListAgentPlans lists plan indexes for one session.
// @Summary      会话计划列表
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/plans [get]
func (h *Handler) ListAgentPlans(c *gin.Context) {
	sessionID := secutils.SanitizeForLog(c.Query("session_id"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "session_id 不能为空"})
		return
	}
	items, err := h.agentPlanService.ListBySession(c.Request.Context(), sessionID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// GetAgentPlan returns one plan with its current body and steps.
// @Summary      计划详情
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/plans/{id} [get]
func (h *Handler) GetAgentPlan(c *gin.Context) {
	view, err := h.agentPlanService.Get(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// UpdateAgentPlanContent saves the user's edit of a draft plan.
// @Summary      保存计划正文
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/plans/{id} [put]
func (h *Handler) UpdateAgentPlanContent(c *gin.Context) {
	var req types.UpdatePlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	view, err := h.agentPlanService.UpdateContent(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), req.Content)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// SaveAgentPlanRevision snapshots the current plan body as a revision.
// @Summary      保存计划版本
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/plans/{id}/revision [post]
func (h *Handler) SaveAgentPlanRevision(c *gin.Context) {
	view, err := h.agentPlanService.SaveRevision(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// ApproveAgentPlan selects the execution mode and readies the plan for a run.
// @Summary      批准计划
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/plans/{id}/approve [post]
func (h *Handler) ApproveAgentPlan(c *gin.Context) {
	var req types.ApproveAgentPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	view, err := h.agentPlanService.Approve(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// RejectAgentPlan marks a draft plan rejected.
// @Summary      驳回计划
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/plans/{id}/reject [post]
func (h *Handler) RejectAgentPlan(c *gin.Context) {
	view, err := h.agentPlanService.Reject(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}
