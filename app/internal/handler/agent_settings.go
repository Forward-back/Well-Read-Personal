package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gaze/internal/errors"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// AgentSettingsHandler exposes the owner-scoped Agent-workspace settings:
// identity, reply style and prompt overrides. JWT-only, like the rest of the
// settings surface.
type AgentSettingsHandler struct {
	service interfaces.AgentSettingsService
}

// NewAgentSettingsHandler creates the Agent-workspace settings handler.
func NewAgentSettingsHandler(service interfaces.AgentSettingsService) *AgentSettingsHandler {
	return &AgentSettingsHandler{service: service}
}

func agentSettingsCaller(c *gin.Context) (uint64, string, bool) {
	ctx := c.Request.Context()
	tenantID, ok := types.TenantIDFromContext(ctx)
	userID, _ := types.UserIDFromContext(ctx)
	if !ok || tenantID == 0 || userID == "" {
		_ = c.Error(errors.NewUnauthorizedError("未登录"))
		return 0, "", false
	}
	return tenantID, userID, true
}

// GetAgentSettings returns the owner's Agent settings, falling back to
// defaults when nothing has been saved yet.
func (h *AgentSettingsHandler) GetAgentSettings(c *gin.Context) {
	tenantID, userID, ok := agentSettingsCaller(c)
	if !ok {
		return
	}
	view, err := h.service.Get(c.Request.Context(), tenantID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// UpdateAgentSettings replaces the identity/instruction fields.
func (h *AgentSettingsHandler) UpdateAgentSettings(c *gin.Context) {
	tenantID, userID, ok := agentSettingsCaller(c)
	if !ok {
		return
	}
	var req types.UpdateAgentSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(errors.NewBadRequestError("参数格式错误").WithDetails(err.Error()))
		return
	}
	view, err := h.service.Update(c.Request.Context(), tenantID, userID, &req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// SetAgentStylePrompt stores one reply-style prompt override.
func (h *AgentSettingsHandler) SetAgentStylePrompt(c *gin.Context) {
	tenantID, userID, ok := agentSettingsCaller(c)
	if !ok {
		return
	}
	var req types.UpdateAgentStylePromptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(errors.NewBadRequestError("参数格式错误").WithDetails(err.Error()))
		return
	}
	view, err := h.service.SetStylePrompt(
		c.Request.Context(), tenantID, userID, c.Param("key"), req.Prompt,
	)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// ResetAgentStylePrompt drops one reply-style prompt override.
func (h *AgentSettingsHandler) ResetAgentStylePrompt(c *gin.Context) {
	tenantID, userID, ok := agentSettingsCaller(c)
	if !ok {
		return
	}
	view, err := h.service.ResetStylePrompt(c.Request.Context(), tenantID, userID, c.Param("key"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// ResetAgentSettings removes the owner's row, restoring every default.
func (h *AgentSettingsHandler) ResetAgentSettings(c *gin.Context) {
	tenantID, userID, ok := agentSettingsCaller(c)
	if !ok {
		return
	}
	view, err := h.service.Reset(c.Request.Context(), tenantID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}
