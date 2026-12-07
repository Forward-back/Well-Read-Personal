package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"gaze/internal/application/service"
	"gaze/internal/middleware"
	"gaze/internal/types"
)

type fakeSkillUsageStats struct {
	stats *service.SkillUsageStats
	err   error
}

func (f *fakeSkillUsageStats) GetStats(
	context.Context, uint64, string,
) (*service.SkillUsageStats, error) {
	return f.stats, f.err
}

func newSkillUsageRouter(h *SkillHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.Use(func(c *gin.Context) {
		c.Set(types.TenantIDContextKey.String(), testSkillTenantID)
		c.Next()
	})
	r.GET("/skills/catalog/:id/usage", h.GetCatalogUsage)
	return r
}

func TestGetCatalogUsageReturnsStats(t *testing.T) {
	usage := &fakeSkillUsageStats{stats: &service.SkillUsageStats{
		SkillID:     "cat-1",
		Calls30Days: 3,
		Weeks:       []service.SkillUsageWeek{{WeekStart: "2026-12-01", Count: 3}},
	}}
	handler := NewSkillHandlerWithUsage(&fakeUsableSkillLister{}, nil, usage)
	router := newSkillUsageRouter(handler)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/skills/catalog/cat-1/usage", nil))
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Success bool                    `json:"success"`
		Data    service.SkillUsageStats `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.True(t, body.Success)
	require.EqualValues(t, 3, body.Data.Calls30Days)
}

func TestGetCatalogUsageWithoutServiceFails(t *testing.T) {
	router := newSkillUsageRouter(NewSkillHandler(&fakeUsableSkillLister{}, nil))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/skills/catalog/cat-1/usage", nil))
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
