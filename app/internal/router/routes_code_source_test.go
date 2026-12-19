package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"gaze/internal/handler"
	"gaze/internal/types"
)

func TestCodeSourceRoutesDeclarePolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := newAPIKeyGuards()
	r := gin.New()
	RegisterKnowledgeBaseRoutes(r.Group("/api/v1"), &handler.KnowledgeBaseHandler{}, g)

	for _, p := range []string{
		"/api/v1/knowledge-bases/:id/code-source/tasks/:task_id",
		"/api/v1/knowledge-bases/:id/code-source/latest",
	} {
		policy, ok := g.apiKeyAuthorizer.Lookup(http.MethodGet, p)
		if !ok {
			t.Fatalf("no API-key policy registered for %s", p)
		}
		if !policy.RequireFullAccess {
			t.Fatalf("policy for %s must require full access", p)
		}
		hasManage := false
		for _, cap := range policy.Capabilities {
			if cap == types.APIKeyCapabilityManageKnowledgeBases {
				hasManage = true
			}
		}
		if !hasManage {
			t.Fatalf("policy for %s capabilities = %#v, want ManageKnowledgeBases", p, policy.Capabilities)
		}
	}
	policy, ok := g.apiKeyAuthorizer.Lookup(http.MethodPost, "/api/v1/knowledge-bases/:id/code-source")
	if !ok || !policy.RequireFullAccess {
		t.Fatalf("POST code-source policy = %+v ok=%v", policy, ok)
	}
}

func TestCodeSourceRoutesDenyKeysWithoutManageCapability(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := newAPIKeyGuards()
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		scope := types.TenantAPIKeyScope{Capabilities: types.StringArray{string(types.APIKeyCapabilityChat)}}
		c.Request = c.Request.WithContext(types.WithTenantAPIKeyScope(c.Request.Context(), scope))
		c.Next()
	})
	engine.Use(g.apiKeyAuthorizer.Middleware())
	RegisterKnowledgeBaseRoutes(engine.Group("/api/v1"), &handler.KnowledgeBaseHandler{}, g)

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/knowledge-bases/kb-1/code-source/tasks/task-1"},
		{http.MethodGet, "/api/v1/knowledge-bases/kb-1/code-source/latest"},
		{http.MethodPost, "/api/v1/knowledge-bases/kb-1/code-source"},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s %s status = %d, want 403 body=%s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}
