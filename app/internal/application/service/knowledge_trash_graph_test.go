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

type restoreGraphKBService struct {
	interfaces.KnowledgeBaseService
	kb *types.KnowledgeBase
}

func (s *restoreGraphKBService) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	return s.kb, nil
}

func TestRebuildSiblingDocumentGraphsRestoresIncomingReferences(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:restore_graph?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&types.Knowledge{}, &types.Chunk{}, &types.KnowledgeNode{}, &types.KnowledgeEdge{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	tenantID := uint64(7)
	kbID := "kb-restore-refs"
	kbRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	graphRepo := repository.NewKnowledgeGraphRepository(db)
	docGraph := &documentVersionService{
		repo:          repository.NewDocumentVersionRepository(db),
		chunkRepo:     chunkRepo,
		knowledgeRepo: kbRepo,
		graphRepo:     graphRepo,
	}

	seed := func(id, title, body string) {
		if err := kbRepo.CreateKnowledge(ctx, &types.Knowledge{
			ID:              id,
			TenantID:        tenantID,
			KnowledgeBaseID: kbID,
			Type:            types.KnowledgeTypeManual,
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
	seed("doc-source", "产品汇报", "# 产品汇报\n\n## 概述\n\n参见 [[系统操作手册]]\n")
	seed("doc-target", "系统操作手册", "# 系统操作手册\n\n## 概述\n\n正文内容\n")

	if err := docGraph.RebuildDocumentGraph(ctx, tenantID, kbID, "doc-target"); err != nil {
		t.Fatalf("build target graph: %v", err)
	}
	if err := docGraph.RebuildDocumentGraph(ctx, tenantID, kbID, "doc-source"); err != nil {
		t.Fatalf("build source graph: %v", err)
	}
	refEdges := func() []*types.KnowledgeEdge {
		nodes, err := graphRepo.ListNodesByKnowledgeBase(ctx, tenantID, kbID, "")
		if err != nil {
			t.Fatalf("list nodes: %v", err)
		}
		sourceIDs := make([]string, 0)
		for _, node := range nodes {
			if node.KnowledgeID == "doc-source" {
				sourceIDs = append(sourceIDs, node.ID)
			}
		}
		edges, _ := graphRepo.ListEdgesFrom(ctx, tenantID, sourceIDs, []string{types.EdgeTypeReferences})
		return edges
	}
	if len(refEdges()) == 0 {
		t.Fatal("expected an initial reference edge")
	}

	// Trashing the target document drops its nodes and every edge pointing at
	// it; restoring only the target cannot bring the source edge back.
	if _, err := graphRepo.DeleteByKnowledge(ctx, tenantID, "doc-target"); err != nil {
		t.Fatalf("delete target graph: %v", err)
	}
	if len(refEdges()) != 0 {
		t.Fatal("expected the reference edge to disappear after trash")
	}
	if err := docGraph.RebuildDocumentGraph(ctx, tenantID, kbID, "doc-target"); err != nil {
		t.Fatalf("rebuild restored graph: %v", err)
	}
	if len(refEdges()) != 0 {
		t.Fatal("restoring the target alone must not restore the source edge")
	}

	svc := &knowledgeService{
		repo:        kbRepo,
		kbService:   &restoreGraphKBService{kb: &types.KnowledgeBase{ID: kbID, TenantID: tenantID, GraphEnabled: true}},
		docVersions: docGraph,
	}
	svc.rebuildSiblingDocumentGraphs(ctx, tenantID, kbID, map[string]struct{}{"doc-target": {}})

	if len(refEdges()) == 0 {
		t.Fatal("expected the sibling sweep to restore the incoming reference edge")
	}
}
