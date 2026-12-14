package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"gaze/internal/handler"
	"gaze/internal/types"
)

func TestRegisterKnowledgeGraphRoutesDeclaresReadPolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := newAPIKeyGuards()
	r := gin.New()
	RegisterKnowledgeGraphRoutes(r.Group("/api/v1"), &handler.KnowledgeGraphHandler{}, g)

	paths := []string{
		"/api/v1/knowledge-bases/:id/graph",
		"/api/v1/knowledge-bases/:id/graph/local",
	}
	for _, p := range paths {
		policy, ok := g.apiKeyAuthorizer.Lookup(http.MethodGet, p)
		if !ok {
			t.Fatalf("no API-key policy registered for %s", p)
		}
		if !policy.RequireFullAccess {
			t.Fatalf("policy for %s must require full access", p)
		}
		if len(policy.Capabilities) != 1 || policy.Capabilities[0] != types.APIKeyCapabilityRetrieve {
			t.Fatalf("policy for %s capabilities = %#v, want retrieve only", p, policy.Capabilities)
		}
	}
}

func TestKnowledgeGraphRoutesDenyKeysWithoutRetrieveCapability(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := newAPIKeyGuards()
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		scope := types.TenantAPIKeyScope{Capabilities: types.StringArray{string(types.APIKeyCapabilityChat)}}
		c.Request = c.Request.WithContext(types.WithTenantAPIKeyScope(c.Request.Context(), scope))
		c.Next()
	})
	engine.Use(g.apiKeyAuthorizer.Middleware())
	RegisterKnowledgeGraphRoutes(engine.Group("/api/v1"), &handler.KnowledgeGraphHandler{}, g)

	for _, p := range []string{"/api/v1/knowledge-bases/kb-1/graph", "/api/v1/knowledge-bases/kb-1/graph/local"} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s status = %d, want 403 body=%s", p, w.Code, w.Body.String())
		}
	}
}
