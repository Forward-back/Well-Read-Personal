package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"gaze/internal/application/repository"
	appservice "gaze/internal/application/service"
	"gaze/internal/middleware"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type stubKnowledgeGraphKBService struct {
	interfaces.KnowledgeBaseService
	kb  *types.KnowledgeBase
	err error
}

func (s *stubKnowledgeGraphKBService) GetKnowledgeBaseByID(_ context.Context, _ string) (*types.KnowledgeBase, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.kb, nil
}

type stubKnowledgeGraphViewService struct {
	interfaces.KnowledgeGraphViewService
	lastQuery  types.KnowledgeGraphQuery
	lastNodeID string
	lastDepth  int
	global     *types.KnowledgeGraphView
	local      *types.KnowledgeGraphLocalView
	err        error
}

func (s *stubKnowledgeGraphViewService) GetGlobalGraph(
	_ context.Context, _ *types.KnowledgeBase, query types.KnowledgeGraphQuery,
) (*types.KnowledgeGraphView, error) {
	s.lastQuery = query
	if s.err != nil {
		return nil, s.err
	}
	return s.global, nil
}

func (s *stubKnowledgeGraphViewService) GetLocalGraph(
	_ context.Context, _ *types.KnowledgeBase, nodeID string, depth int,
) (*types.KnowledgeGraphLocalView, error) {
	s.lastNodeID = nodeID
	s.lastDepth = depth
	if s.err != nil {
		return nil, s.err
	}
	return s.local, nil
}

func newKnowledgeGraphTestRouter(
	kbSvc interfaces.KnowledgeBaseService, viewSvc interfaces.KnowledgeGraphViewService, extra ...gin.HandlerFunc,
) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.Use(func(c *gin.Context) {
		c.Set(types.TenantIDContextKey.String(), uint64(1))
		c.Set(types.UserIDContextKey.String(), "u-test")
		c.Next()
	})
	for _, mw := range extra {
		r.Use(mw)
	}
	h := NewKnowledgeGraphHandler(kbSvc, viewSvc)
	r.GET("/knowledge-bases/:id/graph", h.GetKnowledgeGraph)
	r.GET("/knowledge-bases/:id/graph/local", h.GetKnowledgeGraphLocal)
	return r
}

func TestKnowledgeGraphHandlerReturnsGlobalView(t *testing.T) {
	kbSvc := &stubKnowledgeGraphKBService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}}
	viewSvc := &stubKnowledgeGraphViewService{
		global: &types.KnowledgeGraphView{
			KnowledgeBaseID: "kb-1", GraphEnabled: true,
			TotalNodeCount: 2, TotalEdgeCount: 1, ReturnedNodeCount: 2,
			Nodes: []types.KnowledgeGraphNodeView{{ID: "d1", NodeType: types.NodeTypeDoc, Title: "Doc", Degree: 1}},
			Edges: []types.KnowledgeGraphEdgeView{{FromNodeID: "d1", ToNodeID: "s1", EdgeType: types.EdgeTypeContains, Weight: 1}},
		},
	}
	r := newKnowledgeGraphTestRouter(kbSvc, viewSvc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph?node_types=doc,%20doc_section,doc&folder_path=/docs/", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Success bool                     `json:"success"`
		Data    types.KnowledgeGraphView `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Success || body.Data.KnowledgeBaseID != "kb-1" || len(body.Data.Nodes) != 1 || len(body.Data.Edges) != 1 {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
	if len(viewSvc.lastQuery.NodeTypes) != 2 || viewSvc.lastQuery.NodeTypes[0] != "doc" || viewSvc.lastQuery.NodeTypes[1] != "doc_section" {
		t.Fatalf("node_types query = %#v", viewSvc.lastQuery.NodeTypes)
	}
	if viewSvc.lastQuery.FolderPath != "docs" {
		t.Fatalf("folder_path query = %q, want docs", viewSvc.lastQuery.FolderPath)
	}
}

func TestKnowledgeGraphHandlerValidationAndKBErrors(t *testing.T) {
	kbSvc := &stubKnowledgeGraphKBService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}}
	viewSvc := &stubKnowledgeGraphViewService{global: &types.KnowledgeGraphView{KnowledgeBaseID: "kb-1"}}
	r := newKnowledgeGraphTestRouter(kbSvc, viewSvc)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph?node_types=doc,bogus", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid node_types status = %d, want 400 body=%s", w.Code, w.Body.String())
	}

	missing := newKnowledgeGraphTestRouter(
		&stubKnowledgeGraphKBService{err: repository.ErrKnowledgeBaseNotFound},
		&stubKnowledgeGraphViewService{},
	)
	w = httptest.NewRecorder()
	missing.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/nope/graph", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("kb not found status = %d, want 404 body=%s", w.Code, w.Body.String())
	}

	failing := newKnowledgeGraphTestRouter(kbSvc, &stubKnowledgeGraphViewService{err: context.DeadlineExceeded})
	w = httptest.NewRecorder()
	failing.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("service error status = %d, want 500 body=%s", w.Code, w.Body.String())
	}
}

func TestKnowledgeGraphHandlerAPIKeyScope(t *testing.T) {
	scope := types.TenantAPIKeyScope{KnowledgeBaseIDs: types.StringArray{"kb-other"}}
	scopeMW := func(c *gin.Context) {
		c.Request = c.Request.WithContext(types.WithTenantAPIKeyScope(c.Request.Context(), scope))
		c.Next()
	}
	kbSvc := &stubKnowledgeGraphKBService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}}
	r := newKnowledgeGraphTestRouter(kbSvc, &stubKnowledgeGraphViewService{}, scopeMW)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("out-of-scope API key status = %d, want 403 body=%s", w.Code, w.Body.String())
	}
}

func TestKnowledgeGraphHandlerLocal(t *testing.T) {
	kbSvc := &stubKnowledgeGraphKBService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}}
	viewSvc := &stubKnowledgeGraphViewService{
		local: &types.KnowledgeGraphLocalView{
			KnowledgeGraphView: types.KnowledgeGraphView{
				KnowledgeBaseID: "kb-1", GraphEnabled: true, ReturnedNodeCount: 1,
				Nodes: []types.KnowledgeGraphNodeView{{ID: "d1", NodeType: types.NodeTypeDoc}},
				Edges: []types.KnowledgeGraphEdgeView{},
			},
			CenterNodeID: "d1",
			Center: &types.KnowledgeGraphNodeDetail{
				KnowledgeGraphNodeView: types.KnowledgeGraphNodeView{ID: "d1", NodeType: types.NodeTypeDoc},
				CardSummary:            "summary",
				Metadata:               map[string]interface{}{"language": "go"},
			},
		},
	}
	r := newKnowledgeGraphTestRouter(kbSvc, viewSvc)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph/local", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing node_id status = %d, want 400", w.Code)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph/local?node_id=d1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("local status = %d, want 200 body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Success bool                          `json:"success"`
		Data    types.KnowledgeGraphLocalView `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Success || body.Data.CenterNodeID != "d1" || body.Data.Center == nil || body.Data.Center.CardSummary != "summary" {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
	if viewSvc.lastNodeID != "d1" {
		t.Fatalf("node_id passed = %q, want d1", viewSvc.lastNodeID)
	}
	if viewSvc.lastDepth != 1 {
		t.Fatalf("default depth passed = %d, want 1", viewSvc.lastDepth)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph/local?node_id=d1&depth=2", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("depth 2 status = %d, want 200 body=%s", w.Code, w.Body.String())
	}
	if viewSvc.lastDepth != 2 {
		t.Fatalf("depth passed = %d, want 2", viewSvc.lastDepth)
	}

	for _, bad := range []string{"depth=0", "depth=3", "depth=abc"} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph/local?node_id=d1&"+bad, nil))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400 body=%s", bad, w.Code, w.Body.String())
		}
	}

	notFound := newKnowledgeGraphTestRouter(kbSvc, &stubKnowledgeGraphViewService{err: appservice.ErrKnowledgeGraphNodeNotFound})
	w = httptest.NewRecorder()
	notFound.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/graph/local?node_id=missing", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("node not found status = %d, want 404 body=%s", w.Code, w.Body.String())
	}
}
