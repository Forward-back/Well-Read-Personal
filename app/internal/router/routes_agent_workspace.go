package router

import (
	"github.com/gin-gonic/gin"

	"gaze/internal/handler/session"
)

// RegisterAgentWorkspaceRoutes mounts the Agent-workspace API. These are human
// session-scoped endpoints; API keys are default-denied by the apiKey gate.
func RegisterAgentWorkspaceRoutes(r *gin.RouterGroup, h *session.Handler) {
	if h == nil {
		return
	}
	workspace := r.Group("/agent-workspace")
	{
		workspace.POST("/workspaces", h.CreateAgentWorkspace)
		workspace.GET("/workspaces", h.ListAgentWorkspaces)
		workspace.GET("/workspaces/:id", h.GetAgentWorkspace)
		workspace.PUT("/workspaces/:id", h.UpdateAgentWorkspace)
		workspace.DELETE("/workspaces/:id", h.DeleteAgentWorkspace)
		workspace.GET("/workspaces/:id/sessions", h.ListAgentWorkspaceSessionsInWorkspace)
		workspace.POST("/workspaces/:id/sessions", h.CreateAgentWorkspaceSessionInWorkspace)
		workspace.POST("/sessions", h.CreateAgentWorkspaceSession)
		workspace.GET("/sessions", h.ListAgentWorkspaceSessions)
		workspace.GET("/sessions/:id", h.GetAgentWorkspaceSession)
		workspace.PUT("/sessions/:id", h.UpdateAgentWorkspaceSession)
		workspace.DELETE("/sessions/:id", h.DeleteAgentWorkspaceSession)
		workspace.GET("/sessions/:id/messages", h.ListAgentWorkspaceMessages)
		workspace.POST("/sessions/:id/messages", h.AgentWorkspaceChat)
		workspace.GET("/sessions/:id/pending", h.ListAgentSessionPending)
		workspace.GET("/sessions/:id/events", h.StreamAgentSessionEvents)
		workspace.GET("/pending/:id", h.GetAgentPending)
		workspace.POST("/pending/:id/confirm", h.ConfirmAgentPending)
		workspace.POST("/pending/:id/reject", h.RejectAgentPending)
		workspace.GET("/plans", h.ListAgentPlans)
		workspace.GET("/plans/:id", h.GetAgentPlan)
		workspace.PUT("/plans/:id", h.UpdateAgentPlanContent)
		workspace.POST("/plans/:id/revision", h.SaveAgentPlanRevision)
		workspace.POST("/plans/:id/approve", h.ApproveAgentPlan)
		workspace.POST("/plans/:id/reject", h.RejectAgentPlan)
	}
}
