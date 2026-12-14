package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/types"
)

func setupGraphViewTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + uuid.NewString() + "?mode=memory&cache=shared&_busy_timeout=5000"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Knowledge{}, &types.KnowledgeNode{}, &types.KnowledgeEdge{}))
	return db
}

func seedGraphViewKnowledge(t *testing.T, db *gorm.DB, k *types.Knowledge) {
	t.Helper()
	require.NoError(t, db.Create(k).Error)
}

func seedGraphViewNode(t *testing.T, db *gorm.DB, n *types.KnowledgeNode) {
	t.Helper()
	if n.Metadata == nil {
		n.Metadata = types.JSON(`{}`)
	}
	require.NoError(t, db.Create(n).Error)
}

func seedGraphViewEdge(t *testing.T, db *gorm.DB, e *types.KnowledgeEdge) {
	t.Helper()
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	require.NoError(t, db.Create(e).Error)
}

func TestListGraphNodesJoinsKnowledgeAndFilters(t *testing.T) {
	db := setupGraphViewTestDB(t)
	ctx := context.Background()
	const tenant = uint64(1)
	const kb = "kb-1"

	knowledge := func(id, folder, file, status string, deleted bool) *types.Knowledge {
		k := &types.Knowledge{
			ID:              id,
			TenantID:        tenant,
			KnowledgeBaseID: kb,
			Type:            "document",
			Title:           "title-" + id,
			FileName:        file,
			FolderPath:      folder,
			FolderID:        "folder-" + id,
			ParseStatus:     status,
		}
		if deleted {
			k.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}
		}
		return k
	}
	seedGraphViewKnowledge(t, db, knowledge("k1", "docs", "a.md", types.ParseStatusCompleted, false))
	seedGraphViewKnowledge(t, db, knowledge("k2", "docs/spec", "b.md", types.ParseStatusCompleted, false))
	seedGraphViewKnowledge(t, db, knowledge("k3", "docs2", "c.md", types.ParseStatusCompleted, false))
	seedGraphViewKnowledge(t, db, knowledge("k4", "docs", "gone.md", types.ParseStatusCompleted, true))
	seedGraphViewKnowledge(t, db, knowledge("k5", "docs", "other-kb.md", types.ParseStatusCompleted, false))
	seedGraphViewKnowledge(t, db, knowledge("k6", "docs", "other-tenant.md", types.ParseStatusCompleted, false))
	seedGraphViewKnowledge(t, db, knowledge("k7", "a_b%", "d.md", types.ParseStatusCompleted, false))
	seedGraphViewKnowledge(t, db, knowledge("k8", "a1b%", "e.md", types.ParseStatusCompleted, false))
	// k5 lives in another KB, k6 in another tenant.
	require.NoError(t, db.Model(&types.Knowledge{}).Where("id = ?", "k5").Update("knowledge_base_id", "kb-2").Error)
	require.NoError(t, db.Model(&types.Knowledge{}).Where("id = ?", "k6").Update("tenant_id", 2).Error)

	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k1", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "k1", NodeType: types.NodeTypeDoc, Title: "doc1", Path: "docs"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "s:k1:1", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "k1", NodeType: types.NodeTypeDocSection, ParentID: "d:k1", Title: "sec1", Path: "doc1/sec1"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k2", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "k2", NodeType: types.NodeTypeDoc, Title: "doc2", Path: "docs/spec"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k3", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "k3", NodeType: types.NodeTypeDoc, Title: "doc3", Path: "docs2"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k4", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "k4", NodeType: types.NodeTypeDoc, Title: "gone", Path: "docs"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "orphan", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "orphan.go", Path: "orphan.go"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k5", TenantID: tenant, KnowledgeBaseID: "kb-2", KnowledgeID: "k5", NodeType: types.NodeTypeDoc, Title: "other-kb", Path: "docs"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k6", TenantID: 2, KnowledgeBaseID: kb, KnowledgeID: "k6", NodeType: types.NodeTypeDoc, Title: "other-tenant", Path: "docs"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k7", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "k7", NodeType: types.NodeTypeCodeFile, Title: "wild-card", Path: "a_b%x"})
	seedGraphViewNode(t, db, &types.KnowledgeNode{ID: "d:k8", TenantID: tenant, KnowledgeBaseID: kb, KnowledgeID: "k8", NodeType: types.NodeTypeCodeFile, Title: "wild-miss", Path: "a1b%x"})

	repo := NewKnowledgeGraphRepository(db)

	all, err := repo.ListGraphNodes(ctx, tenant, kb, nil, "")
	require.NoError(t, err)
	ids := make([]string, 0, len(all))
	for _, row := range all {
		ids = append(ids, row.ID)
	}
	require.ElementsMatch(t, []string{"d:k1", "s:k1:1", "d:k2", "d:k3", "orphan", "d:k7", "d:k8"}, ids)

	byID := make(map[string]*types.KnowledgeGraphNodeRow, len(all))
	for _, row := range all {
		byID[row.ID] = row
	}
	require.Equal(t, "a.md", byID["d:k1"].FileName)
	require.Equal(t, "folder-k1", byID["d:k1"].FolderID)
	require.Equal(t, "docs", byID["d:k1"].FolderPath)
	require.Equal(t, "", byID["orphan"].FileName)
	require.Equal(t, "", byID["orphan"].FolderPath)

	folderDocs, err := repo.ListGraphNodes(ctx, tenant, kb, nil, "/docs/")
	require.NoError(t, err)
	folderIDs := make([]string, 0, len(folderDocs))
	for _, row := range folderDocs {
		folderIDs = append(folderIDs, row.ID)
	}
	require.ElementsMatch(t, []string{"d:k1", "s:k1:1", "d:k2"}, folderIDs)

	docsOnly, err := repo.ListGraphNodes(ctx, tenant, kb, []string{types.NodeTypeDoc}, "docs")
	require.NoError(t, err)
	require.Len(t, docsOnly, 2)
	for _, row := range docsOnly {
		require.Equal(t, types.NodeTypeDoc, row.NodeType)
	}

	escaped, err := repo.ListGraphNodes(ctx, tenant, kb, nil, "a_b%")
	require.NoError(t, err)
	require.Len(t, escaped, 1)
	require.Equal(t, "d:k7", escaped[0].ID)
}

func TestGetGraphNodeDetailReturnsSummaryAndMetadata(t *testing.T) {
	db := setupGraphViewTestDB(t)
	ctx := context.Background()
	seedGraphViewKnowledge(t, db, &types.Knowledge{
		ID: "k1", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "doc1", FileName: "a.md", FolderPath: "docs", ParseStatus: types.ParseStatusCompleted,
	})
	seedGraphViewNode(t, db, &types.KnowledgeNode{
		ID: "d:k1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1",
		NodeType: types.NodeTypeDoc, Title: "doc1", Path: "docs",
		CardSummary: "summary text", CardSummarySource: types.CardSummarySourceHeuristic,
		Metadata: types.JSON(`{"language":"go","symbols":["A"]}`),
	})
	seedGraphViewKnowledge(t, db, &types.Knowledge{
		ID: "k2", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "gone", FileName: "g.md", FolderPath: "docs", ParseStatus: types.ParseStatusCompleted,
		DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true},
	})
	seedGraphViewNode(t, db, &types.KnowledgeNode{
		ID: "d:k2", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k2",
		NodeType: types.NodeTypeDoc, Title: "gone", Path: "docs",
	})

	repo := NewKnowledgeGraphRepository(db)
	row, err := repo.GetGraphNodeDetail(ctx, 1, "kb-1", "d:k1")
	require.NoError(t, err)
	require.NotNil(t, row)
	require.Equal(t, "summary text", row.CardSummary)
	require.Equal(t, "a.md", row.FileName)
	require.Contains(t, string(row.Metadata), "language")

	missing, err := repo.GetGraphNodeDetail(ctx, 1, "kb-1", "d:k2")
	require.NoError(t, err)
	require.Nil(t, missing)

	otherKB, err := repo.GetGraphNodeDetail(ctx, 1, "kb-2", "d:k1")
	require.NoError(t, err)
	require.Nil(t, otherKB)
}

func TestListEdgesByKnowledgeBaseIsolatesAndOrders(t *testing.T) {
	db := setupGraphViewTestDB(t)
	ctx := context.Background()
	seedGraphViewEdge(t, db, &types.KnowledgeEdge{ID: "e1", TenantID: 1, KnowledgeBaseID: "kb-1", FromNodeID: "b", ToNodeID: "a", EdgeType: types.EdgeTypeReferences, Weight: 1})
	seedGraphViewEdge(t, db, &types.KnowledgeEdge{ID: "e2", TenantID: 1, KnowledgeBaseID: "kb-1", FromNodeID: "a", ToNodeID: "c", EdgeType: types.EdgeTypeContains, Weight: 1})
	seedGraphViewEdge(t, db, &types.KnowledgeEdge{ID: "e3", TenantID: 1, KnowledgeBaseID: "kb-1", FromNodeID: "a", ToNodeID: "b", EdgeType: types.EdgeTypeImports, Weight: 3})
	seedGraphViewEdge(t, db, &types.KnowledgeEdge{ID: "e4", TenantID: 1, KnowledgeBaseID: "kb-2", FromNodeID: "a", ToNodeID: "b", EdgeType: types.EdgeTypeImports, Weight: 1})
	seedGraphViewEdge(t, db, &types.KnowledgeEdge{ID: "e5", TenantID: 2, KnowledgeBaseID: "kb-1", FromNodeID: "a", ToNodeID: "b", EdgeType: types.EdgeTypeImports, Weight: 1})

	repo := NewKnowledgeGraphRepository(db)
	edges, err := repo.ListEdgesByKnowledgeBase(ctx, 1, "kb-1")
	require.NoError(t, err)
	require.Len(t, edges, 3)
	require.Equal(t, []string{"e3", "e2", "e1"}, []string{edges[0].ID, edges[1].ID, edges[2].ID})
}

func TestCountKnowledgeParseStatuses(t *testing.T) {
	db := setupGraphViewTestDB(t)
	ctx := context.Background()
	statuses := map[string]string{
		"k1": types.ParseStatusPending,
		"k2": types.ParseStatusProcessing,
		"k3": types.ParseStatusFinalizing,
		"k4": types.ParseStatusFailed,
		"k5": types.ParseStatusCompleted,
		"k6": types.ParseStatusFailed,
	}
	for id, status := range statuses {
		k := &types.Knowledge{
			ID: id, TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
			Title: id, ParseStatus: status,
		}
		if id == "k6" {
			k.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}
		}
		seedGraphViewKnowledge(t, db, k)
	}
	seedGraphViewKnowledge(t, db, &types.Knowledge{
		ID: "k7", TenantID: 1, KnowledgeBaseID: "kb-2", Type: "document",
		Title: "other-kb", ParseStatus: types.ParseStatusFailed,
	})

	repo := NewKnowledgeGraphRepository(db)
	pending, failed, err := repo.CountKnowledgeParseStatuses(ctx, 1, "kb-1")
	require.NoError(t, err)
	require.EqualValues(t, 3, pending)
	require.EqualValues(t, 1, failed)

	pending, failed, err = repo.CountKnowledgeParseStatuses(ctx, 1, "kb-empty")
	require.NoError(t, err)
	require.EqualValues(t, 0, pending)
	require.EqualValues(t, 0, failed)
}
