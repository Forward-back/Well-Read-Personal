package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"gaze/internal/application/service"
	apperrors "gaze/internal/errors"
)

// skillUsageStatsService is the aggregate read side of the Agent skill usage
// ledger. Recording happens on the turn path, not behind HTTP.
type skillUsageStatsService interface {
	GetStats(ctx context.Context, tenantID uint64, skillID string) (*service.SkillUsageStats, error)
}

// GetCatalogUsage returns the 30-day call count, last call time and 12-week
// trend for one skill.
// @Summary      技能使用统计
// @Description  Returns Agent turn usage aggregates for one catalog skill. Only successful turns that ran with the skill bound to the session are counted.
// @Tags         Skills
// @Produce      json
// @Param        id   path      string  true  "Skill catalog ID"
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /skills/catalog/{id}/usage [get]
func (h *SkillHandler) GetCatalogUsage(c *gin.Context) {
	if h.usage == nil {
		_ = c.Error(apperrors.NewInternalServerError("skill usage is not configured"))
		return
	}
	stats, err := h.usage.GetStats(
		c.Request.Context(), sandboxConfigTenantID(c), c.Param("id"),
	)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": stats})
}
