package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	apperrors "gaze/internal/errors"
	"gaze/internal/middleware"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type codeSourceHandlerService struct {
	interfaces.KnowledgeService
	startTask    *types.CodeSourceSyncTaskView
	startExisting *types.CodeSourceSyncTaskView
	startErr     error
	getView      *types.CodeSourceSyncTaskView
	getErr       error
	latestView   *types.CodeSourceSyncTaskView
	latestErr    error
	lastKBID     string
}

func (s *codeSourceHandlerService) StartCodeSourceSync(
	_ context.Context, kbID string, _ *types.CodeSourceRequest,
) (*types.CodeSourceSyncTaskView, *types.CodeSourceSyncTaskView, error) {
	s.lastKBID = kbID
	return s.startTask, s.startExisting, s.startErr
}

func (s *codeSourceHandlerService) GetCodeSourceSyncTask(
	_ context.Context, kbID, taskID string,
) (*types.CodeSourceSyncTaskView, error) {
	s.lastKBID = kbID + "/" + taskID
	return s.getView, s.getErr
}

func (s *codeSourceHandlerService) GetLatestCodeSourceSyncTask(
	_ context.Context, kbID string,
) (*types.CodeSourceSyncTaskView, error) {
	s.lastKBID = kbID
	return s.latestView, s.latestErr
}

func newCodeSourceHandlerRouter(svc interfaces.KnowledgeService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	h := &KnowledgeBaseHandler{knowledgeService: svc}
	router.POST("/knowledge-bases/:id/code-source", h.SyncCodeSource)
	router.GET("/knowledge-bases/:id/code-source/tasks/:task_id", h.GetCodeSourceSyncTask)
	router.GET("/knowledge-bases/:id/code-source/latest", h.GetLatestCodeSourceSyncTask)
	return router
}

func TestSyncCodeSourceReturnsAcceptedTask(t *testing.T) {
	svc := &codeSourceHandlerService{startTask: &types.CodeSourceSyncTaskView{
		ID: "task-1", TaskID: "task-1", Status: types.CodeSourceTaskPending,
		KnowledgeBaseID: "kb-1", SourceKey: "git-abc",
	}}
	router := newCodeSourceHandlerRouter(svc)
	body, _ := json.Marshal(types.CodeSourceRequest{Kind: types.CodeSourceGit, URL: "https://example.invalid/repo"})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/knowledge-bases/kb-1/code-source", bytes.NewReader(body)))
	if w.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Success bool                          `json:"success"`
		Data    *types.CodeSourceSyncTaskView `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.Success || resp.Data == nil || resp.Data.TaskID != "task-1" {
		t.Fatalf("response = %+v", resp)
	}
	if svc.lastKBID != "kb-1" {
		t.Fatalf("kb id = %q", svc.lastKBID)
	}
}

func TestSyncCodeSourceConflictReturnsExistingTask(t *testing.T) {
	existing := &types.CodeSourceSyncTaskView{ID: "task-running", TaskID: "task-running", Status: types.CodeSourceTaskRunning}
	svc := &codeSourceHandlerService{startExisting: existing}
	router := newCodeSourceHandlerRouter(svc)
	body, _ := json.Marshal(types.CodeSourceRequest{Kind: types.CodeSourceLocal, Path: "/repo"})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/knowledge-bases/kb-1/code-source", bytes.NewReader(body)))
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Success bool                          `json:"success"`
		Data    *types.CodeSourceSyncTaskView `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Success || resp.Data == nil || resp.Data.TaskID != "task-running" {
		t.Fatalf("response = %+v", resp)
	}
}

func TestSyncCodeSourceValidationError(t *testing.T) {
	svc := &codeSourceHandlerService{startErr: apperrors.NewValidationError("kind 仅支持 local 或 git")}
	router := newCodeSourceHandlerRouter(svc)
	body, _ := json.Marshal(types.CodeSourceRequest{Kind: types.CodeSourceGit, URL: "x"})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/knowledge-bases/kb-1/code-source", bytes.NewReader(body)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 body=%s", w.Code, w.Body.String())
	}
}

func TestGetCodeSourceSyncTaskAndLatest(t *testing.T) {
	view := &types.CodeSourceSyncTaskView{ID: "task-1", TaskID: "task-1", Status: types.CodeSourceTaskSucceeded}
	svc := &codeSourceHandlerService{getView: view, latestView: nil}
	router := newCodeSourceHandlerRouter(svc)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/code-source/tasks/task-1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("task status = %d body=%s", w.Code, w.Body.String())
	}
	if svc.lastKBID != "kb-1/task-1" {
		t.Fatalf("service args = %q", svc.lastKBID)
	}
	var resp struct {
		Success bool                          `json:"success"`
		Data    *types.CodeSourceSyncTaskView `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || !resp.Success || resp.Data == nil || resp.Data.ID != "task-1" {
		t.Fatalf("task response = %+v err=%v", resp, err)
	}

	svc.getErr = apperrors.NewNotFoundError("同步任务不存在")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/code-source/tasks/missing", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing task status = %d, want 404", w.Code)
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/knowledge-bases/kb-1/code-source/latest", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("latest status = %d body=%s", w.Code, w.Body.String())
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"data":null`)) {
		t.Fatalf("latest without task must return null data: %s", w.Body.String())
	}
}
