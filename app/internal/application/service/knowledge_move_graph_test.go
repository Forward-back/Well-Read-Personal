package service

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/application/repository"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type moveGraphKBService struct {
	interfaces.KnowledgeBaseService
	kbs map[string]*types.KnowledgeBase
}

func (s *moveGraphKBService) GetKnowledgeBaseByID(_ context.Context, id string) (*types.KnowledgeBase, error) {
	return s.kbs[id], nil
}

func newMoveGraphFixture(t *testing.T) (
	*gorm.DB, *knowledgeService, interfaces.KnowledgeGraphRepository,
	interfaces.KnowledgeRepository, interfaces.ChunkRepository, uint64,
) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&types.Knowledge{}, &types.Chunk{}, &types.KnowledgeNode{}, &types.KnowledgeEdge{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tenantID := uint64(7)
	kbRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	graphRepo := repository.NewKnowledgeGraphRepository(db)
	docGraph := &documentVersionService{
		repo:          repository.NewDocumentVersionRepository(db),
		chunkRepo:     chunkRepo,
		knowledgeRepo: kbRepo,
		graphRepo:     graphRepo,
	}
	kbService := &moveGraphKBService{kbs: map[string]*types.KnowledgeBase{
		"kb-src": {ID: "kb-src", TenantID: tenantID, GraphEnabled: true},
		"kb-dst": {ID: "kb-dst", TenantID: tenantID, GraphEnabled: true},
	}}
	svc := &knowledgeService{
		repo:        kbRepo,
		kbService:   kbService,
		docVersions: docGraph,
		graphRepo:   graphRepo,
	}
	return db, svc, graphRepo, kbRepo, chunkRepo, tenantID
}

func seedMoveGraphDoc(
	t *testing.T, kbRepo interfaces.KnowledgeRepository, chunkRepo interfaces.ChunkRepository,
	tenantID uint64, kbID, id, title, body string, knowledgeType string,
) {
	t.Helper()
	ctx := context.Background()
	if err := kbRepo.CreateKnowledge(ctx, &types.Knowledge{
		ID:              id,
		TenantID:        tenantID,
		KnowledgeBaseID: kbID,
		Type:            knowledgeType,
		Title:           title,
		Description:     title,
		FileName:        title + ".md",
		FileType:        "md",
		ParseStatus:     types.ParseStatusCompleted,
		EnableStatus:    "enabled",
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}); err != nil {
		t.Fatalf("seed knowledge %s: %v", id, err)
	}
	if err := chunkRepo.CreateChunks(ctx, chunksFromMarkdown(id, kbID, tenantID, body)); err != nil {
		t.Fatalf("seed chunks %s: %v", id, err)
	}
}

func graphNodesInKB(
	t *testing.T, graphRepo interfaces.KnowledgeGraphRepository, tenantID uint64, kbID string,
) map[string]*types.KnowledgeNode {
	t.Helper()
	nodes, err := graphRepo.ListNodesByKnowledgeBase(context.Background(), tenantID, kbID, "")
	if err != nil {
		t.Fatalf("list nodes %s: %v", kbID, err)
	}
	out := make(map[string]*types.KnowledgeNode, len(nodes))
	for _, node := range nodes {
		out[node.ID] = node
	}
	return out
}

func referenceEdgesFromKnowledge(
	t *testing.T, graphRepo interfaces.KnowledgeGraphRepository, tenantID uint64,
	nodes map[string]*types.KnowledgeNode, knowledgeID string,
) []*types.KnowledgeEdge {
	t.Helper()
	fromIDs := make([]string, 0)
	for id, node := range nodes {
		if node.KnowledgeID == knowledgeID {
			fromIDs = append(fromIDs, id)
		}
	}
	edges, err := graphRepo.ListEdgesFrom(context.Background(), tenantID, fromIDs, []string{types.EdgeTypeReferences})
	if err != nil {
		t.Fatalf("list edges: %v", err)
	}
	return edges
}

func TestSyncMovedKnowledgeGraphMovesNodesAndRebuildsTarget(t *testing.T) {
	db, svc, graphRepo, kbRepo, chunkRepo, tenantID := newMoveGraphFixture(t)
	ctx := context.Background()
	seedMoveGraphDoc(t, kbRepo, chunkRepo, tenantID, "kb-src", "doc-guide", "操作指南",
		"# 操作指南\n\n## 概述\n\n正文内容\n", "manual")
	seedMoveGraphDoc(t, kbRepo, chunkRepo, tenantID, "kb-src", "doc-report", "产品汇报",
		"# 产品汇报\n\n## 概述\n\n参见 [[操作指南]]\n", "manual")
	seedMoveGraphDoc(t, kbRepo, chunkRepo, tenantID, "kb-dst", "doc-deploy", "部署说明",
		"# 部署说明\n\n## 概述\n\n参考 [[操作指南]]\n", "manual")

	if err := svc.docVersions.RebuildDocumentGraph(ctx, tenantID, "kb-src", "doc-guide"); err != nil {
		t.Fatalf("build source guide graph: %v", err)
	}
	if err := svc.docVersions.RebuildDocumentGraph(ctx, tenantID, "kb-src", "doc-report"); err != nil {
		t.Fatalf("build source report graph: %v", err)
	}
	if err := svc.docVersions.RebuildDocumentGraph(ctx, tenantID, "kb-dst", "doc-deploy"); err != nil {
		t.Fatalf("build target deploy graph: %v", err)
	}
	srcNodes := graphNodesInKB(t, graphRepo, tenantID, "kb-src")
	if len(referenceEdgesFromKnowledge(t, graphRepo, tenantID, srcNodes, "doc-report")) == 0 {
		t.Fatal("expected a source reference edge before the move")
	}

	// Simulate the DB effects of moveKnowledgeReuseVectors before graph sync.
	if err := db.Model(&types.Knowledge{}).Where("id = ?", "doc-guide").
		Update("knowledge_base_id", "kb-dst").Error; err != nil {
		t.Fatalf("update knowledge kb: %v", err)
	}
	if err := db.Model(&types.Chunk{}).Where("knowledge_id = ?", "doc-guide").
		Update("knowledge_base_id", "kb-dst").Error; err != nil {
		t.Fatalf("update chunk kb: %v", err)
	}
	moved, err := kbRepo.GetKnowledgeByID(ctx, tenantID, "doc-guide")
	if err != nil || moved == nil {
		t.Fatalf("reload moved knowledge: %v", err)
	}
	targetKB, _ := svc.kbService.GetKnowledgeBaseByID(ctx, "kb-dst")
	if err := svc.syncMovedKnowledgeGraph(ctx, moved, targetKB); err != nil {
		t.Fatalf("sync moved graph: %v", err)
	}

	srcNodes = graphNodesInKB(t, graphRepo, tenantID, "kb-src")
	for _, node := range srcNodes {
		if node.KnowledgeID == "doc-guide" {
			t.Fatalf("source KB still has moved node %s", node.ID)
		}
	}
	if edges := referenceEdgesFromKnowledge(t, graphRepo, tenantID, srcNodes, "doc-report"); len(edges) != 0 {
		t.Fatalf("source reference edge must disappear after the move, got %d", len(edges))
	}

	dstNodes := graphNodesInKB(t, graphRepo, tenantID, "kb-dst")
	movedNodes := 0
	for _, node := range dstNodes {
		if node.KnowledgeID == "doc-guide" {
			movedNodes++
			if node.KnowledgeBaseID != "kb-dst" {
				t.Fatalf("rebuilt node %s keeps source kb %s", node.ID, node.KnowledgeBaseID)
			}
		}
	}
	if movedNodes == 0 {
		t.Fatal("expected the moved document graph in the target KB")
	}

	// The sibling sweep resolves incoming references from target documents.
	svc.rebuildSiblingDocumentGraphs(ctx, tenantID, "kb-dst", map[string]struct{}{"doc-guide": {}})
	dstNodes = graphNodesInKB(t, graphRepo, tenantID, "kb-dst")
	if edges := referenceEdgesFromKnowledge(t, graphRepo, tenantID, dstNodes, "doc-deploy"); len(edges) == 0 {
		t.Fatal("expected the target sibling reference edge to the moved document")
	}
}

func TestSyncMovedKnowledgeGraphSkipsDisabledTargetAndCode(t *testing.T) {
	db, svc, graphRepo, kbRepo, chunkRepo, tenantID := newMoveGraphFixture(t)
	ctx := context.Background()
	svc.kbService.(*moveGraphKBService).kbs["kb-dst"].GraphEnabled = false
	seedMoveGraphDoc(t, kbRepo, chunkRepo, tenantID, "kb-src", "doc-guide", "操作指南",
		"# 操作指南\n\n## 概述\n\n正文内容\n", "manual")
	if err := svc.docVersions.RebuildDocumentGraph(ctx, tenantID, "kb-src", "doc-guide"); err != nil {
		t.Fatalf("build source graph: %v", err)
	}
	if err := db.Model(&types.Knowledge{}).Where("id = ?", "doc-guide").
		Update("knowledge_base_id", "kb-dst").Error; err != nil {
		t.Fatalf("update knowledge kb: %v", err)
	}
	moved, _ := kbRepo.GetKnowledgeByID(ctx, tenantID, "doc-guide")
	targetKB, _ := svc.kbService.GetKnowledgeBaseByID(ctx, "kb-dst")
	if err := svc.syncMovedKnowledgeGraph(ctx, moved, targetKB); err != nil {
		t.Fatalf("sync moved graph: %v", err)
	}
	if nodes := graphNodesInKB(t, graphRepo, tenantID, "kb-src"); len(nodes) != 0 {
		t.Fatalf("expected source graph cleanup, got %d nodes", len(nodes))
	}
	if nodes := graphNodesInKB(t, graphRepo, tenantID, "kb-dst"); len(nodes) != 0 {
		t.Fatalf("disabled target KB must not be rebuilt, got %d nodes", len(nodes))
	}

	// A code file has no document graph: stale rows are removed, target stays empty.
	svc.kbService.(*moveGraphKBService).kbs["kb-dst"].GraphEnabled = true
	seedMoveGraphDoc(t, kbRepo, chunkRepo, tenantID, "kb-src", "code-file", "main.go",
		"package main\n", types.KnowledgeTypeCode)
	if err := graphRepo.CreateNode(ctx, &types.KnowledgeNode{
		ID: "k:code-file", TenantID: tenantID, KnowledgeBaseID: "kb-src", KnowledgeID: "code-file",
		NodeType: types.NodeTypeCodeFile, Title: "main.go", GraphVersion: 1,
	}); err != nil {
		t.Fatalf("seed code node: %v", err)
	}
	if err := db.Model(&types.Knowledge{}).Where("id = ?", "code-file").
		Update("knowledge_base_id", "kb-dst").Error; err != nil {
		t.Fatalf("update code kb: %v", err)
	}
	codeRow, _ := kbRepo.GetKnowledgeByID(ctx, tenantID, "code-file")
	if err := svc.syncMovedKnowledgeGraph(ctx, codeRow, targetKB); err != nil {
		t.Fatalf("sync moved code graph: %v", err)
	}
	if node, _ := graphRepo.GetNode(ctx, "k:code-file"); node != nil {
		t.Fatal("moved code file node must be removed from the source graph")
	}
	for _, node := range graphNodesInKB(t, graphRepo, tenantID, "kb-dst") {
		if node.KnowledgeID == "code-file" {
			t.Fatalf("code file must not be rebuilt as a document graph node: %s", node.ID)
		}
	}
}
