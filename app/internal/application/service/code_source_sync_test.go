package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/application/repository"
	"gaze/internal/engine"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/hibiken/asynq"
)

type codeSourceTaskEnqueuer struct {
	mu    sync.Mutex
	tasks []*asynq.Task
	err   error
}

func (e *codeSourceTaskEnqueuer) Enqueue(task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return nil, e.err
	}
	e.tasks = append(e.tasks, task)
	return &asynq.TaskInfo{ID: task.Type()}, nil
}

func (e *codeSourceTaskEnqueuer) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.tasks)
}

func newCodeSourceServiceFixture(t *testing.T, models ...any) (
	*gorm.DB, *knowledgeService, interfaces.CodeSourceSyncTaskRepository,
	interfaces.KnowledgeRepository, interfaces.ChunkRepository,
) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	all := append([]any{&types.CodeSourceSyncTask{}}, models...)
	if err := db.AutoMigrate(all...); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	kbRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	taskRepo := repository.NewCodeSourceSyncTaskRepository(db)
	kbService := &moveGraphKBService{kbs: map[string]*types.KnowledgeBase{
		"kb-1": {ID: "kb-1", TenantID: 7},
	}}
	svc := &knowledgeService{
		repo:            kbRepo,
		chunkRepo:       chunkRepo,
		kbService:       kbService,
		codeSourceTasks: taskRepo,
	}
	return db, svc, taskRepo, kbRepo, chunkRepo
}

func codeSourceTestCtx() context.Context {
	return context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
}

type codeSyncKBService struct {
	interfaces.KnowledgeBaseService
	kb      *types.KnowledgeBase
	updates int
}

func (s *codeSyncKBService) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	return s.kb, nil
}

func (s *codeSyncKBService) UpdateKnowledgeBase(context.Context, string, string, string, *types.KnowledgeBaseConfig) (*types.KnowledgeBase, error) {
	s.updates++
	return s.kb, nil
}

func TestStartCodeSourceSyncAdmitsWithoutTouchingSource(t *testing.T) {
	_, svc, taskRepo, _, _ := newCodeSourceServiceFixture(t)
	enqueuer := &codeSourceTaskEnqueuer{}
	svc.task = enqueuer
	ctx := codeSourceTestCtx()

	// A git URL that cannot be cloned in tests still admits instantly: the
	// request path must not clone or stat anything.
	req := &types.CodeSourceRequest{Kind: types.CodeSourceGit, URL: "https://example.invalid/never-cloned"}
	task, existing, err := svc.StartCodeSourceSync(ctx, "kb-1", req)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if existing != nil {
		t.Fatalf("unexpected existing task: %+v", existing)
	}
	if task == nil || task.Status != types.CodeSourceTaskPending || task.SourceKey == "" {
		t.Fatalf("unexpected task view: %+v", task)
	}
	wantKey, _ := codeSourceKey(req)
	if task.SourceKey != wantKey {
		t.Fatalf("source key = %q, want %q", task.SourceKey, wantKey)
	}
	if enqueuer.count() != 1 {
		t.Fatalf("enqueue count = %d, want 1", enqueuer.count())
	}
	var payload types.CodeSourceSyncPayload
	if err := json.Unmarshal(enqueuer.tasks[0].Payload(), &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.TaskID != task.ID || payload.KnowledgeBaseID != "kb-1" || payload.TenantID != 7 {
		t.Fatalf("payload = %+v, want task_id=%s kb=kb-1 tenant=7", payload, task.ID)
	}
	if payload.Request.URL != req.URL || payload.Request.Kind != types.CodeSourceGit {
		t.Fatalf("payload request = %+v", payload.Request)
	}

	// A second admission for the same KB and source returns the active task.
	second, conflict, err := svc.StartCodeSourceSync(ctx, "kb-1", req)
	if err != nil || second != nil {
		t.Fatalf("second start: task=%v existing=%v err=%v", second, conflict, err)
	}
	if conflict == nil || conflict.ID != task.ID {
		t.Fatalf("conflict task = %+v, want %s", conflict, task.ID)
	}
	if enqueuer.count() != 1 {
		t.Fatalf("duplicate admission enqueued a second task")
	}
	active, _ := taskRepo.FindActive(ctx, 7, "kb-1", wantKey)
	if active == nil || active.ID != task.ID {
		t.Fatalf("active task lookup = %+v", active)
	}
}

func TestStartCodeSourceSyncMarksFailedWhenEnqueueFails(t *testing.T) {
	_, svc, taskRepo, _, _ := newCodeSourceServiceFixture(t)
	svc.task = &codeSourceTaskEnqueuer{err: errors.New("redis down")}
	ctx := codeSourceTestCtx()
	req := &types.CodeSourceRequest{Kind: types.CodeSourceLocal, Path: t.TempDir()}
	if _, _, err := svc.StartCodeSourceSync(ctx, "kb-1", req); err == nil {
		t.Fatal("expected enqueue error")
	}
	key, _ := codeSourceKey(req)
	row, err := taskRepo.FindActive(ctx, 7, "kb-1", key)
	if err != nil {
		t.Fatalf("find active: %v", err)
	}
	if row != nil {
		t.Fatalf("failed task must release the active slot: %+v", row)
	}
	latest, _ := taskRepo.GetLatestForKB(ctx, 7, "kb-1")
	if latest == nil || latest.Status != types.CodeSourceTaskFailed || !strings.Contains(latest.Error, "redis down") {
		t.Fatalf("latest task = %+v", latest)
	}
}

func TestStartCodeSourceSyncValidationAndAuth(t *testing.T) {
	_, svc, _, _, _ := newCodeSourceServiceFixture(t)
	svc.task = &codeSourceTaskEnqueuer{}
	if _, _, err := svc.StartCodeSourceSync(context.Background(), "kb-1",
		&types.CodeSourceRequest{Kind: types.CodeSourceGit, URL: "x"}); err == nil {
		t.Fatal("missing tenant must fail")
	}
	if _, _, err := svc.StartCodeSourceSync(codeSourceTestCtx(), "kb-1",
		&types.CodeSourceRequest{Kind: types.CodeSourceGit, URL: "  "}); err == nil {
		t.Fatal("empty git URL must fail")
	}
}

type codeSourceFakeEngine struct {
	engine.RAGEngine
	mu     sync.Mutex
	calls  map[string]int
	failed map[string]bool
}

func (e *codeSourceFakeEngine) IngestDocument(
	_ context.Context, _, documentID, fileName, _, _ string, _ []engine.IngestChunk, _ *engine.DocumentMetadata,
) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.calls == nil {
		e.calls = map[string]int{}
	}
	key := fileName
	if key == "" {
		key = documentID
	}
	e.calls[key]++
	if e.failed[key] {
		return errors.New("embedding backend rejected " + key)
	}
	return nil
}

func (e *codeSourceFakeEngine) DeleteDocument(context.Context, string) error { return nil }

func (e *codeSourceFakeEngine) callCount(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls[name]
}

func codeSourceTaskFor(t *testing.T, taskRepo interfaces.CodeSourceSyncTaskRepository, tenantID uint64, taskID string) *types.CodeSourceSyncTask {
	t.Helper()
	row, err := taskRepo.GetByID(context.Background(), tenantID, taskID)
	if err != nil || row == nil {
		t.Fatalf("load task %s: %v", taskID, err)
	}
	return row
}

func TestProcessCodeSourceSyncResumesFailedFilesOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package main\n\nfunc A() {}\n"), 0o644); err != nil {
		t.Fatalf("write a.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package main\n\nfunc B() {}\n"), 0o644); err != nil {
		t.Fatalf("write b.go: %v", err)
	}
	db, svc, taskRepo, kbRepo, _ := newCodeSourceServiceFixture(t,
		&types.Knowledge{}, &types.Chunk{}, &types.KnowledgeNode{}, &types.KnowledgeEdge{})
	_ = db
	fake := &codeSourceFakeEngine{failed: map[string]bool{"b.go": true}}
	svc.ragEngine = fake
	ctx := codeSourceTestCtx()
	req := &types.CodeSourceRequest{Kind: types.CodeSourceLocal, Path: dir}
	key, err := codeSourceKey(req)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	task := &types.CodeSourceSyncTask{
		ID: "sync-1", TenantID: 7, KnowledgeBaseID: "kb-1", SourceKey: key,
		Status: types.CodeSourceTaskPending, CreatedAt: time.Now(),
	}
	if err := taskRepo.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	payloadBytes, _ := json.Marshal(types.CodeSourceSyncPayload{
		TenantID: 7, KnowledgeBaseID: "kb-1", TaskID: task.ID, Request: *req,
	})
	asynqTask := asynq.NewTask(types.TypeCodeSourceSync, payloadBytes)

	firstCtx := types.WithTaskRetryMetadata(context.Background(), 0, 2)
	if err := svc.ProcessCodeSourceSync(firstCtx, asynqTask); err == nil {
		t.Fatal("expected partial push failure")
	}
	row := codeSourceTaskFor(t, taskRepo, 7, task.ID)
	if row.Status != types.CodeSourceTaskPending {
		t.Fatalf("retryable failure status = %q, want pending", row.Status)
	}
	if !strings.Contains(row.Error, "1 files failed") {
		t.Fatalf("task error = %q", row.Error)
	}
	var firstResult types.CodeSourceSyncResult
	if err := json.Unmarshal([]byte(row.Result), &firstResult); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if len(firstResult.FailedFiles) != 1 || firstResult.FailedFiles[0] != "b.go" {
		t.Fatalf("failed files = %v, want [b.go]", firstResult.FailedFiles)
	}
	rows, _ := kbRepo.ListKnowledgeByKnowledgeBaseID(ctx, 7, "kb-1")
	if len(rows) != 2 {
		t.Fatalf("knowledge rows = %d, want 2", len(rows))
	}
	statusByTitle := map[string]string{}
	for _, r := range rows {
		statusByTitle[r.Title] = r.EngineSyncStatus
	}
	if statusByTitle["a.go"] != types.EngineSyncStatusSynced || statusByTitle["b.go"] != types.EngineSyncStatusFailed {
		t.Fatalf("engine sync status after first attempt = %#v", statusByTitle)
	}

	// The transient failure clears; the retry must only re-push b.go.
	fake.mu.Lock()
	fake.failed = map[string]bool{}
	fake.mu.Unlock()
	secondCtx := types.WithTaskRetryMetadata(context.Background(), 1, 2)
	if err := svc.ProcessCodeSourceSync(secondCtx, asynqTask); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	row = codeSourceTaskFor(t, taskRepo, 7, task.ID)
	if row.Status != types.CodeSourceTaskSucceeded || row.Error != "" || row.FinishedAt == nil {
		t.Fatalf("task after retry = %+v", row)
	}
	if fake.callCount("a.go") != 1 {
		t.Fatalf("a.go pushed %d times, want 1 (unchanged synced file must be skipped)", fake.callCount("a.go"))
	}
	if fake.callCount("b.go") != 2 {
		t.Fatalf("b.go pushed %d times, want 2 (initial failure + retry)", fake.callCount("b.go"))
	}
	rows, _ = kbRepo.ListKnowledgeByKnowledgeBaseID(ctx, 7, "kb-1")
	if len(rows) != 2 {
		t.Fatalf("retry created duplicate knowledge rows: %d", len(rows))
	}
	for _, r := range rows {
		if r.EngineSyncStatus != types.EngineSyncStatusSynced {
			t.Fatalf("knowledge %s status = %q after retry", r.Title, r.EngineSyncStatus)
		}
	}
	var retryResult types.CodeSourceSyncResult
	if err := json.Unmarshal([]byte(row.Result), &retryResult); err != nil {
		t.Fatalf("decode retry result: %v", err)
	}
	if len(retryResult.FailedFiles) != 0 {
		t.Fatalf("retry failed files = %v", retryResult.FailedFiles)
	}
	if retryResult.Files != 0 {
		t.Fatalf("retry re-created %d files, want 0", retryResult.Files)
	}
}

func TestProcessCodeSourceSyncSucceededAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	db, svc, taskRepo, _, _ := newCodeSourceServiceFixture(t,
		&types.Knowledge{}, &types.Chunk{}, &types.KnowledgeNode{}, &types.KnowledgeEdge{})
	svc.ragEngine = &codeSourceFakeEngine{}
	svc.graphRepo = repository.NewKnowledgeGraphRepository(db)
	kbSvc := &codeSyncKBService{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 7}}
	svc.kbService = kbSvc
	ctx := codeSourceTestCtx()
	req := &types.CodeSourceRequest{Kind: types.CodeSourceLocal, Path: dir}
	key, _ := codeSourceKey(req)
	task := &types.CodeSourceSyncTask{
		ID: "sync-ok", TenantID: 7, KnowledgeBaseID: "kb-1", SourceKey: key,
		Status: types.CodeSourceTaskPending, CreatedAt: time.Now(),
	}
	if err := taskRepo.Create(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	payloadBytes, _ := json.Marshal(types.CodeSourceSyncPayload{
		TenantID: 7, KnowledgeBaseID: "kb-1", TaskID: task.ID, Request: *req,
	})
	asynqTask := asynq.NewTask(types.TypeCodeSourceSync, payloadBytes)
	if err := svc.ProcessCodeSourceSync(context.Background(), asynqTask); err != nil {
		t.Fatalf("process: %v", err)
	}
	row := codeSourceTaskFor(t, taskRepo, 7, task.ID)
	if row.Status != types.CodeSourceTaskSucceeded || row.Result == "" || row.Attempt != 1 {
		t.Fatalf("task = %+v", row)
	}
	if kbSvc.updates != 0 || kbSvc.kb.GraphEnabled {
		t.Fatalf("code sync must not enable graph: updates=%d graph_enabled=%v", kbSvc.updates, kbSvc.kb.GraphEnabled)
	}
	var result types.CodeSourceSyncResult
	if err := json.Unmarshal([]byte(row.Result), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.Files != 1 || result.DurationMs < 0 {
		t.Fatalf("result = %+v", result)
	}
	// A redelivery after success must ack without doing work.
	if err := svc.ProcessCodeSourceSync(context.Background(), asynqTask); err != nil {
		t.Fatalf("idempotent redelivery: %v", err)
	}
	row = codeSourceTaskFor(t, taskRepo, 7, task.ID)
	if row.Attempt != 1 {
		t.Fatalf("successful task re-ran: attempt = %d", row.Attempt)
	}
}

func TestReplaceGraphReplacesNodesAndEdgesInOneCall(t *testing.T) {
	db, _, _, _, _ := newCodeSourceServiceFixture(t, &types.KnowledgeNode{}, &types.KnowledgeEdge{})
	graphRepo := repository.NewKnowledgeGraphRepository(db)
	ctx := codeSourceTestCtx()
	tenantID := uint64(7)
	node := func(id, knowledgeID, title string) *types.KnowledgeNode {
		return &types.KnowledgeNode{ID: id, TenantID: tenantID, KnowledgeBaseID: "kb-1",
			KnowledgeID: knowledgeID, NodeType: types.NodeTypeCodeFile, Title: title, GraphVersion: 1}
	}
	for _, n := range []*types.KnowledgeNode{node("k:one", "k1", "one.go"), node("k:two", "k2", "two.go"), node("k:three", "k3", "three.go")} {
		if err := graphRepo.CreateNode(ctx, n); err != nil {
			t.Fatalf("seed node %s: %v", n.ID, err)
		}
	}
	if err := graphRepo.UpsertEdges(ctx, []*types.KnowledgeEdge{
		{ID: "e-out", TenantID: tenantID, KnowledgeBaseID: "kb-1", FromNodeID: "k:one", ToNodeID: "k:two", EdgeType: types.EdgeTypeImports, Weight: 1},
		{ID: "e-in", TenantID: tenantID, KnowledgeBaseID: "kb-1", FromNodeID: "k:three", ToNodeID: "k:one", EdgeType: types.EdgeTypeImports, Weight: 1},
	}); err != nil {
		t.Fatalf("seed edges: %v", err)
	}
	newNodes := []*types.KnowledgeNode{node("k:one", "k1", "one-v2.go"), node("k:new", "k1b", "new.go")}
	newEdges := []*types.KnowledgeEdge{
		{ID: "e-new", TenantID: tenantID, KnowledgeBaseID: "kb-1", FromNodeID: "k:one", ToNodeID: "k:new", EdgeType: types.EdgeTypeImports, Weight: 1},
	}
	if err := graphRepo.ReplaceGraph(ctx, tenantID, "kb-1", []string{"k1", "k2", "k1b"}, newNodes, newEdges); err != nil {
		t.Fatalf("replace graph: %v", err)
	}
	nodes, err := graphRepo.ListNodesByKnowledgeBase(ctx, tenantID, "kb-1", "")
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	byID := map[string]*types.KnowledgeNode{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	if byID["k:one"] == nil || byID["k:new"] == nil || byID["k:two"] != nil || byID["k:three"] == nil {
		t.Fatalf("nodes after replace = %#v", byID)
	}
	if byID["k:one"].Title != "one-v2.go" {
		t.Fatalf("k:one title = %q, want replaced title", byID["k:one"].Title)
	}
	edges, err := graphRepo.ListEdgesByKnowledgeBase(ctx, tenantID, "kb-1")
	if err != nil {
		t.Fatalf("list edges: %v", err)
	}
	edgeIDs := map[string]bool{}
	for _, e := range edges {
		edgeIDs[e.ID] = true
	}
	if edgeIDs["e-out"] {
		t.Fatal("old outgoing edge must be removed with the replaced node set")
	}
	if !edgeIDs["e-new"] {
		t.Fatal("new edge must be inserted in the same call")
	}
	if !edgeIDs["e-in"] {
		t.Fatal("incoming edge from another knowledge row must be preserved")
	}
}
