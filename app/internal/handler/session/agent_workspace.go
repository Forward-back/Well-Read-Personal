package session

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"gaze/internal/errors"
	"gaze/internal/event"
	"gaze/internal/logger"
	"gaze/internal/types"
	secutils "gaze/internal/utils"
)

// CreateAgentWorkspace creates a workspace with its knowledge-base scope.
// @Summary      创建工作区
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/workspaces [post]
func (h *Handler) CreateAgentWorkspace(c *gin.Context) {
	var req types.CreateAgentWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	view, err := h.agentWorkspaceService.CreateWorkspace(c.Request.Context(), &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": view})
}

// ListAgentWorkspaces lists the caller's workspaces.
// @Summary      工作区列表
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/workspaces [get]
func (h *Handler) ListAgentWorkspaces(c *gin.Context) {
	views, err := h.agentWorkspaceService.ListWorkspaces(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": views})
}

// GetAgentWorkspace returns one workspace.
// @Summary      工作区详情
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/workspaces/{id} [get]
func (h *Handler) GetAgentWorkspace(c *gin.Context) {
	view, err := h.agentWorkspaceService.GetWorkspace(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// UpdateAgentWorkspace patches title and/or KB scope.
// @Summary      更新工作区
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/workspaces/{id} [put]
func (h *Handler) UpdateAgentWorkspace(c *gin.Context) {
	var req types.UpdateAgentWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	view, err := h.agentWorkspaceService.UpdateWorkspace(
		c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), &req,
	)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// DeleteAgentWorkspace removes a workspace and cascades its sessions.
// @Summary      删除工作区
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/workspaces/{id} [delete]
func (h *Handler) DeleteAgentWorkspace(c *gin.Context) {
	if err := h.agentWorkspaceService.DeleteWorkspace(c.Request.Context(), secutils.SanitizeForLog(c.Param("id"))); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// CreateAgentWorkspaceSessionInWorkspace creates a session under a workspace.
// @Summary      在工作区创建会话
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/workspaces/{id}/sessions [post]
func (h *Handler) CreateAgentWorkspaceSessionInWorkspace(c *gin.Context) {
	var req types.CreateAgentWorkspaceSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	req.WorkspaceID = secutils.SanitizeForLog(c.Param("id"))
	view, err := h.agentWorkspaceService.CreateSession(c.Request.Context(), &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": view})
}

// ListAgentWorkspaceSessionsInWorkspace lists one workspace's sessions.
// @Summary      工作区会话列表
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/workspaces/{id}/sessions [get]
func (h *Handler) ListAgentWorkspaceSessionsInWorkspace(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "100"))
	views, total, err := h.agentWorkspaceService.ListSessions(
		c.Request.Context(), &types.Pagination{Page: page, PageSize: pageSize},
		c.Query("keyword"), secutils.SanitizeForLog(c.Param("id")),
	)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": views, "total": total, "page": page, "page_size": pageSize})
}

// CreateAgentWorkspaceSession opens an Agent-workspace session.
// @Summary      创建智能体会话
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/sessions [post]
func (h *Handler) CreateAgentWorkspaceSession(c *gin.Context) {
	var req types.CreateAgentWorkspaceSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	view, err := h.agentWorkspaceService.CreateSession(c.Request.Context(), &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": view})
}

// ListAgentWorkspaceSessions lists workspace sessions only.
// @Summary      智能体会话列表
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/sessions [get]
func (h *Handler) ListAgentWorkspaceSessions(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	views, total, err := h.agentWorkspaceService.ListSessions(
		c.Request.Context(), &types.Pagination{Page: page, PageSize: pageSize},
		c.Query("keyword"), c.Query("workspace_id"),
	)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": views, "total": total, "page": page, "page_size": pageSize})
}

// GetAgentWorkspaceSession returns one workspace session.
// @Summary      智能体会话详情
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/sessions/{id} [get]
func (h *Handler) GetAgentWorkspaceSession(c *gin.Context) {
	view, err := h.agentWorkspaceService.GetSession(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// UpdateAgentWorkspaceSession patches title/model/scope.
// @Summary      更新智能体会话
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/sessions/{id} [put]
func (h *Handler) UpdateAgentWorkspaceSession(c *gin.Context) {
	var req types.UpdateAgentWorkspaceSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	view, err := h.agentWorkspaceService.UpdateSession(
		c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), &req,
	)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// DeleteAgentWorkspaceSession removes a workspace session.
// @Summary      删除智能体会话
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/sessions/{id} [delete]
func (h *Handler) DeleteAgentWorkspaceSession(c *gin.Context) {
	if err := h.agentWorkspaceService.DeleteSession(c.Request.Context(), secutils.SanitizeForLog(c.Param("id"))); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ListAgentWorkspaceMessages returns the message history (with agent_steps).
// @Summary      智能体会话消息
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/sessions/{id}/messages [get]
func (h *Handler) ListAgentWorkspaceMessages(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "100"))
	messages, err := h.agentWorkspaceService.ListMessages(
		c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), page, pageSize,
	)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"messages": messages}})
}

// AgentWorkspaceChat runs one workspace turn and streams agent events (SSE).
// @Summary      智能体对话（SSE）
// @Tags         智能体工作区
// @Accept       json
// @Produce      text/event-stream
// @Security     Bearer
// @Router       /agent-workspace/sessions/{id}/messages [post]
func (h *Handler) AgentWorkspaceChat(c *gin.Context) {
	ctx := c.Request.Context()
	sessionID := secutils.SanitizeForLog(c.Param("id"))
	var req types.AgentWorkspaceRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		c.Error(errors.NewBadRequestError("query 不能为空"))
		return
	}
	session, err := h.sessionService.GetOwnedSession(ctx, sessionID)
	if err != nil || session == nil || session.Surface != types.AgentWorkspaceSurface {
		c.Error(errors.NewNotFoundError("会话不存在"))
		return
	}

	requestID := uuid.NewString()
	if id := getRequestID(c); id != "" {
		requestID = id
	}
	userMessage, err := h.createUserMessage(ctx, sessionID, query, requestID, nil, nil, nil, "web", nil)
	if err != nil {
		c.Error(errors.NewInternalServerError(err.Error()))
		return
	}
	assistantMessage, err := h.createAssistantMessage(ctx, &types.Message{
		SessionID:   sessionID,
		Role:        "assistant",
		IsCompleted: false,
		RequestID:   requestID,
		ModelID:     session.SummaryModelID,
	})
	if err != nil {
		c.Error(errors.NewInternalServerError(err.Error()))
		return
	}

	eventBus := event.NewEventBus()
	asyncCtx, cancel := context.WithCancel(logger.CloneContext(ctx))
	receivedAt := time.Now()
	streamHandler := h.setupStreamHandler(asyncCtx, sessionID, assistantMessage.ID, requestID, session.TenantID, receivedAt, assistantMessage, eventBus)
	// Stop requests only cancel the turn here; persistence happens once the
	// turn goroutine returns so a stopped/failed turn keeps its partial answer.
	eventBus.On(event.EventStop, func(context.Context, event.Event) error {
		cancel()
		return nil
	})
	h.startStopWatcher(logger.CloneContext(context.WithoutCancel(ctx)), sessionID, assistantMessage.ID, eventBus)
	h.writeAgentQueryEvent(asyncCtx, sessionID, userMessage.ID, userMessage.CreatedAt, assistantMessage)

	go func() {
		defer cancel()
		turnErr := h.agentWorkspaceService.RunTurn(asyncCtx, session, assistantMessage.ID, query, strings.TrimSpace(req.PlanID), strings.TrimSpace(req.DraftKnowledgeID), eventBus)
		if turnErr != nil {
			logger.Errorf(asyncCtx, "agent workspace turn failed: %v", turnErr)
			if asyncCtx.Err() == nil {
				_ = eventBus.Emit(asyncCtx, event.Event{
					Type:      event.EventError,
					SessionID: sessionID,
					Data: event.ErrorData{
						Error:     turnErr.Error(),
						Stage:     "agent_workspace",
						SessionID: sessionID,
					},
				})
			}
		}
		// Persist from the turn goroutine (not the HTTP handler): a client may
		// disconnect mid-stream while the turn keeps running, and the message
		// must still be finalized with the full or partial answer.
		if strings.TrimSpace(assistantMessage.Content) == "" {
			if streamed := streamHandler.StreamedAnswer(); streamed != "" {
				assistantMessage.Content = streamed
			}
		}
		h.completeAssistantMessage(context.WithoutCancel(ctx), assistantMessage, "", "")
	}()

	// New/default-titled sessions get an async LLM title after the first turn,
	// mirroring the QA chat surface. "新会话" is the legacy default title.
	needsTitle := strings.TrimSpace(session.Title) == "" || session.Title == "新会话"
	if needsTitle {
		titleSession := session
		if session.Title != "" {
			clone := *session
			clone.Title = ""
			titleSession = &clone
		}
		h.sessionService.GenerateTitleAsync(asyncCtx, titleSession, query, session.SummaryModelID, eventBus)
	}

	setSSEHeaders(c)
	h.handleAgentEventsForSSE(c.Request.Context(), c, sessionID, assistantMessage.ID, requestID, eventBus, needsTitle, nil)
}

// ListAgentSessionPending returns every pending task of one workspace session
// (all statuses), normalizing read-observed expired tasks first.
// @Summary      会话 pending 列表
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/sessions/{id}/pending [get]
func (h *Handler) ListAgentSessionPending(c *gin.Context) {
	ctx := c.Request.Context()
	sessionID := secutils.SanitizeForLog(c.Param("id"))
	if _, ok := h.requireOwnedAgentWorkspaceSession(c, sessionID); !ok {
		return
	}
	views, err := h.agentPendingService.ListBySession(ctx, sessionID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"pending": views}})
}

// StreamAgentSessionEvents pushes pending terminal states for one workspace
// session over SSE. The first frame is a snapshot so a GET/list race cannot
// miss a transition.
// @Summary      会话事件流（SSE）
// @Tags         智能体工作区
// @Produce      text/event-stream
// @Security     Bearer
// @Router       /agent-workspace/sessions/{id}/events [get]
func (h *Handler) StreamAgentSessionEvents(c *gin.Context) {
	ctx := c.Request.Context()
	sessionID := secutils.SanitizeForLog(c.Param("id"))
	if _, ok := h.requireOwnedAgentWorkspaceSession(c, sessionID); !ok {
		return
	}
	views, err := h.agentPendingService.ListBySession(ctx, sessionID)
	if err != nil {
		c.Error(err)
		return
	}
	setSSEHeaders(c)
	c.Writer.Flush()
	c.SSEvent("message", types.AgentPendingEvent{
		Type:      types.AgentPendingEventSnapshot,
		SessionID: sessionID,
		Pending:   views,
	})
	c.Writer.Flush()
	known := make(map[string]string, len(views))
	for _, view := range views {
		if view != nil {
			known[view.ID] = view.Status
		}
	}
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			_, _ = c.Writer.Write([]byte(": ping\n\n"))
			c.Writer.Flush()
		case <-poll.C:
			latest, err := h.agentPendingService.ListBySession(ctx, sessionID)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				logger.Warnf(ctx, "agent session events: list pending failed session=%s: %v", sessionID, err)
				continue
			}
			current := make(map[string]struct{}, len(latest))
			for _, view := range latest {
				if view == nil {
					continue
				}
				current[view.ID] = struct{}{}
				prev, seen := known[view.ID]
				known[view.ID] = view.Status
				if !types.IsTerminalAgentPendingStatus(view.Status) {
					continue
				}
				if seen && prev == view.Status {
					continue
				}
				c.SSEvent("message", types.AgentPendingEvent{
					Type:      types.AgentPendingEventTerminal,
					SessionID: sessionID,
					Task:      view,
				})
				c.Writer.Flush()
			}
			for id := range known {
				if _, ok := current[id]; !ok {
					delete(known, id)
				}
			}
		}
	}
}

func (h *Handler) requireOwnedAgentWorkspaceSession(c *gin.Context, sessionID string) (*types.Session, bool) {
	session, err := h.sessionService.GetOwnedSession(c.Request.Context(), sessionID)
	if err != nil || session == nil || session.Surface != types.AgentWorkspaceSurface {
		c.Error(errors.NewNotFoundError("会话不存在"))
		return nil, false
	}
	return session, true
}

// GetAgentPending returns one L2/L3 dry-run task with its preview.
// @Summary      待确认任务详情
// @Tags         智能体工作区
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/pending/{id} [get]
func (h *Handler) GetAgentPending(c *gin.Context) {
	view, err := h.agentPendingService.Get(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

// ConfirmAgentPending applies a pending L2/L3 change after owner confirmation.
// @Summary      确认并执行待确认任务
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/pending/{id}/confirm [post]
func (h *Handler) ConfirmAgentPending(c *gin.Context) {
	var req types.AgentConfirmRequest
	_ = c.ShouldBindJSON(&req)
	result, err := h.agentPendingService.Confirm(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// RejectAgentPending discards a pending L2/L3 change without writing anything.
// @Summary      驳回待确认任务
// @Tags         智能体工作区
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /agent-workspace/pending/{id}/reject [post]
func (h *Handler) RejectAgentPending(c *gin.Context) {
	var req types.AgentConfirmRequest
	_ = c.ShouldBindJSON(&req)
	view, err := h.agentPendingService.Reject(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}
