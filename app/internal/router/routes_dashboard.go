package router

import (
	"github.com/gin-gonic/gin"

	"gaze/internal/handler"
)

// RegisterDashboardRoutes mounts the personal board API. JWT-only: routes that
// are not declared through apiKeyGroup helpers stay denied for X-API-Key.
func RegisterDashboardRoutes(r *gin.RouterGroup, h *handler.DashboardHandler) {
	if h == nil {
		return
	}
	dashboard := r.Group("/dashboard")
	{
		dashboard.GET("/daily", h.Daily)
		dashboard.GET("/day", h.Day)
		dashboard.GET("/timeline", h.Timeline)
		dashboard.GET("/timeline/node", h.TimelineNode)
	}
}
