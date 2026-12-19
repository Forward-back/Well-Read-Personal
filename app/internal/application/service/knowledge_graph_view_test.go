package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/application/repository"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

func setupGraphViewServiceDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + uuid.NewString() + "?mode=memory&cache=shared&_busy_timeout=5000"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Knowledge{}, &types.KnowledgeNode{}, &types.KnowledgeEdge{}))
	return db
}

func seedGraphViewSvcKnowledge(t *testing.T, db *gorm.DB, k *types.Knowledge) {
	t.Helper()
	require.NoError(t, db.Create(k).Error)
}

func seedGraphViewSvcNode(t *testing.T, db *gorm.DB, n *types.KnowledgeNode) {
	t.Helper()
	if n.Metadata == nil {
		n.Metadata = types.JSON(`{}`)
	}
	require.NoError(t, db.Create(n).Error)
}

func seedGraphViewSvcEdge(t *testing.T, db *gorm.DB, from, to, edgeType string, weight float64) *types.KnowledgeEdge {
	t.Helper()
	edge := &types.KnowledgeEdge{
		ID: uuid.NewString(), TenantID: 1, KnowledgeBaseID: "kb-1",
		FromNodeID: from, ToNodeID: to, EdgeType: edgeType, Weight: weight,
	}
	require.NoError(t, db.Create(edge).Error)
	return edge
}

func newGraphViewSvcForTest(db *gorm.DB) interfaces.KnowledgeGraphViewService {
	return NewKnowledgeGraphViewService(repository.NewKnowledgeGraphRepository(db))
}

func TestKnowledgeGraphViewDisabledReturnsEmpty(t *testing.T) {
	db := setupGraphViewServiceDB(t)
	ctx := context.Background()
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "d:k1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1", NodeType: types.NodeTypeDoc, Title: "doc"})
	svc := newGraphViewSvcForTest(db)
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: false}

	view, err := svc.GetGlobalGraph(ctx, kb, types.KnowledgeGraphQuery{NodeTypes: []string{"doc,not-a-type"}})
	require.NoError(t, err)
	require.False(t, view.GraphEnabled)
	require.Empty(t, view.Nodes)
	require.NotNil(t, view.Nodes)
	require.Empty(t, view.Edges)
	require.NotNil(t, view.Edges)
	require.Zero(t, view.TotalNodeCount)
	require.Zero(t, view.TotalEdgeCount)
	require.Zero(t, view.ReturnedNodeCount)
	require.Zero(t, view.PendingKnowledgeCount)
	require.Zero(t, view.FailedKnowledgeCount)

	local, err := svc.GetLocalGraph(ctx, kb, "d:k1", 1)
	require.NoError(t, err)
	require.False(t, local.GraphEnabled)
	require.Nil(t, local.Center)
	require.Equal(t, "d:k1", local.CenterNodeID)
	require.Empty(t, local.Nodes)
}

func TestKnowledgeGraphViewGlobalDegreesFiltersAndCounts(t *testing.T) {
	db := setupGraphViewServiceDB(t)
	ctx := context.Background()
	seedGraphViewSvcKnowledge(t, db, &types.Knowledge{
		ID: "k1", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "doc1", FileName: "a.md", FolderPath: "docs", ParseStatus: types.ParseStatusCompleted,
	})
	seedGraphViewSvcKnowledge(t, db, &types.Knowledge{
		ID: "k2", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "code", FileName: "main.go", FolderPath: "src", ParseStatus: types.ParseStatusCompleted,
	})
	seedGraphViewSvcKnowledge(t, db, &types.Knowledge{
		ID: "k3", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "pending", ParseStatus: types.ParseStatusProcessing,
	})
	seedGraphViewSvcKnowledge(t, db, &types.Knowledge{
		ID: "k4", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "broken", ParseStatus: types.ParseStatusFailed,
	})
	seedGraphViewSvcKnowledge(t, db, &types.Knowledge{
		ID: "k5", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "gone", ParseStatus: types.ParseStatusCompleted,
		DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true},
	})

	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "d1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1", NodeType: types.NodeTypeDoc, Title: "Doc1", Path: "docs"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "s1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1", NodeType: types.NodeTypeDocSection, ParentID: "d1", Title: "S1", Path: "Doc1 / S1"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "s2", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1", NodeType: types.NodeTypeDocSection, ParentID: "d1", Title: "S2", Path: "Doc1 / S2"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "c1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k2", NodeType: types.NodeTypeCodeFile, Title: "main.go", Path: "main.go"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "orphan", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "orphan.go", Path: "orphan.go"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "gone", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k5", NodeType: types.NodeTypeDoc, Title: "Gone", Path: ""})

	seedGraphViewSvcEdge(t, db, "d1", "s1", types.EdgeTypeContains, 1)
	seedGraphViewSvcEdge(t, db, "d1", "s2", types.EdgeTypeContains, 1)
	seedGraphViewSvcEdge(t, db, "s1", "s2", types.EdgeTypeReferences, 1)
	seedGraphViewSvcEdge(t, db, "c1", "d1", types.EdgeTypeReferences, 2)
	seedGraphViewSvcEdge(t, db, "gone", "d1", types.EdgeTypeContains, 1)

	svc := newGraphViewSvcForTest(db)
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}

	view, err := svc.GetGlobalGraph(ctx, kb, types.KnowledgeGraphQuery{})
	require.NoError(t, err)
	require.True(t, view.GraphEnabled)
	require.EqualValues(t, 5, view.TotalNodeCount)
	require.EqualValues(t, 4, view.TotalEdgeCount)
	require.EqualValues(t, 5, view.ReturnedNodeCount)
	require.False(t, view.Truncated)
	require.Equal(t, 1, view.PendingKnowledgeCount)
	require.Equal(t, 1, view.FailedKnowledgeCount)
	require.Len(t, view.Edges, 4)

	byID := map[string]types.KnowledgeGraphNodeView{}
	for _, node := range view.Nodes {
		byID[node.ID] = node
	}
	require.Equal(t, 3, byID["d1"].Degree)
	require.Equal(t, 2, byID["d1"].OutDegree)
	require.Equal(t, 1, byID["d1"].InDegree)
	require.Equal(t, types.GraphPathKindFolder, byID["d1"].PathKind)
	require.Equal(t, "a.md", byID["d1"].FileName)
	require.Equal(t, "docs", byID["d1"].FolderPath)
	require.Equal(t, 2, byID["s1"].Degree)
	require.Equal(t, 1, byID["s1"].InDegree)
	require.Equal(t, 1, byID["s1"].OutDegree)
	require.Equal(t, types.GraphPathKindHeading, byID["s1"].PathKind)
	require.Equal(t, 2, byID["s2"].Degree)
	require.Equal(t, 2, byID["s2"].InDegree)
	require.Equal(t, 1, byID["c1"].Degree)
	require.Equal(t, types.GraphPathKindFile, byID["c1"].PathKind)
	require.Equal(t, 0, byID["orphan"].Degree)

	docsOnly, err := svc.GetGlobalGraph(ctx, kb, types.KnowledgeGraphQuery{NodeTypes: []string{types.NodeTypeDoc}})
	require.NoError(t, err)
	require.EqualValues(t, 1, docsOnly.TotalNodeCount)
	require.EqualValues(t, 0, docsOnly.TotalEdgeCount)
	require.Equal(t, 0, docsOnly.Nodes[0].Degree)

	folder, err := svc.GetGlobalGraph(ctx, kb, types.KnowledgeGraphQuery{FolderPath: "docs"})
	require.NoError(t, err)
	require.EqualValues(t, 3, folder.TotalNodeCount)
	require.EqualValues(t, 3, folder.TotalEdgeCount)
	for _, node := range folder.Nodes {
		require.NotEqual(t, "c1", node.ID)
	}
	for _, node := range folder.Nodes {
		if node.ID == "d1" {
			require.Equal(t, 2, node.Degree)
		}
	}

	empty, err := svc.GetGlobalGraph(ctx, kb, types.KnowledgeGraphQuery{FolderPath: "nope"})
	require.NoError(t, err)
	require.Empty(t, empty.Nodes)
	require.Empty(t, empty.Edges)
	require.Zero(t, empty.TotalNodeCount)
	require.False(t, empty.Truncated)
}

func TestSelectGlobalGraphNodesTruncationAndAncestors(t *testing.T) {
	node := func(id, nodeType, parent, title string) *types.KnowledgeGraphNodeRow {
		return &types.KnowledgeGraphNodeRow{ID: id, NodeType: nodeType, ParentID: parent, Title: title}
	}
	degreeMaps := func(degrees map[string]int) (map[string]int, map[string]int) {
		in := map[string]int{}
		out := map[string]int{}
		for id, deg := range degrees {
			out[id] = deg
		}
		return in, out
	}

	nodes := map[string]*types.KnowledgeGraphNodeRow{
		"hub":  node("hub", types.NodeTypeDoc, "", "hub"),
		"secA": node("secA", types.NodeTypeDocSection, "docA", "secA"),
		"secB": node("secB", types.NodeTypeDocSection, "docB", "secB"),
		"code": node("code", types.NodeTypeCodeFile, "", "code"),
		"docA": node("docA", types.NodeTypeDoc, "", "docA"),
		"docB": node("docB", types.NodeTypeDoc, "", "docB"),
	}
	in, out := degreeMaps(map[string]int{"hub": 10, "secA": 5, "secB": 5, "code": 4, "docA": 2, "docB": 3})
	selected, truncated := selectGlobalGraphNodes(nodes, in, out, 4)
	require.True(t, truncated)
	require.Equal(t, map[string]bool{"hub": true, "secB": true, "code": true, "docB": true}, selected)

	// Tie-break: equal degree prefers doc > code_file > doc_section, then title, then id.
	tieNodes := map[string]*types.KnowledgeGraphNodeRow{
		"z-doc":     node("z-doc", types.NodeTypeDoc, "", "z"),
		"a-code":    node("a-code", types.NodeTypeCodeFile, "", "a"),
		"a-section": node("a-section", types.NodeTypeDocSection, "", "a"),
	}
	in, out = degreeMaps(map[string]int{"z-doc": 1, "a-code": 1, "a-section": 1})
	selected, truncated = selectGlobalGraphNodes(tieNodes, in, out, 1)
	require.True(t, truncated)
	require.Equal(t, map[string]bool{"z-doc": true}, selected)

	selected, truncated = selectGlobalGraphNodes(tieNodes, in, out, 2)
	require.True(t, truncated)
	require.Equal(t, map[string]bool{"z-doc": true, "a-code": true}, selected)

	// Below the limit: everything is selected, no truncation.
	selected, truncated = selectGlobalGraphNodes(tieNodes, in, out, 10)
	require.False(t, truncated)
	require.Len(t, selected, 3)
}

func TestKnowledgeGraphViewLocalIncludesParentsNeighborsAndDetail(t *testing.T) {
	db := setupGraphViewServiceDB(t)
	ctx := context.Background()
	seedGraphViewSvcKnowledge(t, db, &types.Knowledge{
		ID: "k1", TenantID: 1, KnowledgeBaseID: "kb-1", Type: "document",
		Title: "Doc1", FileName: "a.md", FolderPath: "docs", ParseStatus: types.ParseStatusCompleted,
	})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{
		ID: "d1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1",
		NodeType: types.NodeTypeDoc, Title: "Doc1", Path: "docs",
		CardSummary: "doc card", CardSummarySource: types.CardSummarySourceHeuristic,
	})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "s1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1", NodeType: types.NodeTypeDocSection, ParentID: "d1", Title: "S1", Path: "Doc1 / S1"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{
		ID: "s2", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "k1",
		NodeType: types.NodeTypeDocSection, ParentID: "s1", Title: "S2", Path: "Doc1 / S1 / S2",
		CardSummary: "section card", CardSummarySource: types.CardSummarySourceHeuristic,
	})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{
		ID: "n1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "",
		NodeType: types.NodeTypeCodeFile, Title: "n1.go", Path: "n1.go",
		Metadata: types.JSON(`{"language":"go","symbols":["Foo"],"imports":["x"],"imported_by":["y"],"imported_by_count":2}`),
	})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "n2", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "n2.go", Path: "n2.go"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "n3", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeDoc, Title: "N3", Path: ""})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "x-other-kb", TenantID: 1, KnowledgeBaseID: "kb-2", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "other.go", Path: "other.go"})

	seedGraphViewSvcEdge(t, db, "d1", "s1", types.EdgeTypeContains, 1)
	seedGraphViewSvcEdge(t, db, "s1", "s2", types.EdgeTypeContains, 1)
	seedGraphViewSvcEdge(t, db, "n1", "s2", types.EdgeTypeImports, 3)
	seedGraphViewSvcEdge(t, db, "s2", "n2", types.EdgeTypeReferences, 1)
	seedGraphViewSvcEdge(t, db, "s2", "n3", types.EdgeTypeReferences, 2)
	seedGraphViewSvcEdge(t, db, "n1", "n2", types.EdgeTypeImports, 1)

	svc := newGraphViewSvcForTest(db)
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}

	view, err := svc.GetLocalGraph(ctx, kb, "s2", 1)
	require.NoError(t, err)
	require.True(t, view.GraphEnabled)
	require.Equal(t, "s2", view.CenterNodeID)
	require.NotNil(t, view.Center)
	require.Equal(t, "s2", view.Center.ID)
	require.Equal(t, "section card", view.Center.CardSummary)
	require.Equal(t, 4, view.Center.Degree)
	require.Equal(t, 2, view.Center.InDegree)
	require.Equal(t, 2, view.Center.OutDegree)
	require.EqualValues(t, 6, view.TotalNodeCount)
	require.EqualValues(t, 6, view.TotalEdgeCount)
	require.EqualValues(t, 6, view.ReturnedNodeCount)
	require.False(t, view.Truncated)
	ids := make([]string, 0, len(view.Nodes))
	for _, node := range view.Nodes {
		ids = append(ids, node.ID)
	}
	require.ElementsMatch(t, []string{"d1", "s1", "s2", "n1", "n2", "n3"}, ids)
	require.Len(t, view.Edges, 6)

	// Code-file center: trimmed metadata keeps scalars, drops arrays.
	codeView, err := svc.GetLocalGraph(ctx, kb, "n1", 1)
	require.NoError(t, err)
	require.NotNil(t, codeView.Center)
	require.Equal(t, "go", codeView.Center.Metadata["language"])
	require.EqualValues(t, 2, codeView.Center.Metadata["imported_by_count"])
	_, hasSymbols := codeView.Center.Metadata["symbols"]
	require.False(t, hasSymbols)
	_, hasImports := codeView.Center.Metadata["imports"]
	require.False(t, hasImports)
	_, hasImportedBy := codeView.Center.Metadata["imported_by"]
	require.False(t, hasImportedBy)
	codeIDs := make([]string, 0, len(codeView.Nodes))
	for _, node := range codeView.Nodes {
		codeIDs = append(codeIDs, node.ID)
	}
	require.ElementsMatch(t, []string{"n1", "s2", "n2"}, codeIDs)
	require.Len(t, codeView.Edges, 3)

	// Unknown node / other KB node both report not found.
	_, err = svc.GetLocalGraph(ctx, kb, "missing", 1)
	require.True(t, errors.Is(err, ErrKnowledgeGraphNodeNotFound))
	_, err = svc.GetLocalGraph(ctx, kb, "x-other-kb", 1)
	require.True(t, errors.Is(err, ErrKnowledgeGraphNodeNotFound))
}

func TestKnowledgeGraphViewLocalTruncatesNeighbors(t *testing.T) {
	db := setupGraphViewServiceDB(t)
	ctx := context.Background()
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "center", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeDoc, Title: "Center", Path: ""})
	nodes := make([]*types.KnowledgeNode, 0, 305)
	edges := make([]*types.KnowledgeEdge, 0, 305)
	for i := 0; i < 305; i++ {
		id := fmt.Sprintf("n-%03d", i)
		nodes = append(nodes, &types.KnowledgeNode{
			ID: id, TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "",
			NodeType: types.NodeTypeCodeFile, Title: id, Path: id + ".go", Metadata: types.JSON(`{}`),
		})
		edges = append(edges, &types.KnowledgeEdge{
			ID: uuid.NewString(), TenantID: 1, KnowledgeBaseID: "kb-1",
			FromNodeID: "center", ToNodeID: id, EdgeType: types.EdgeTypeReferences, Weight: float64(i + 1),
		})
	}
	require.NoError(t, db.CreateInBatches(nodes, 100).Error)
	require.NoError(t, db.CreateInBatches(edges, 100).Error)

	svc := newGraphViewSvcForTest(db)
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}
	view, err := svc.GetLocalGraph(ctx, kb, "center", 1)
	require.NoError(t, err)
	require.True(t, view.Truncated)
	require.EqualValues(t, 306, view.TotalNodeCount)
	require.EqualValues(t, 300, view.ReturnedNodeCount)
	require.Len(t, view.Nodes, 300)
	require.Len(t, view.Edges, 299)
	kept := map[string]bool{}
	for _, node := range view.Nodes {
		kept[node.ID] = true
	}
	require.True(t, kept["n-304"])
	require.True(t, kept["n-006"])
	require.False(t, kept["n-005"])
	require.False(t, kept["n-000"])
}

func TestKnowledgeGraphViewLocalDepthTwo(t *testing.T) {
	db := setupGraphViewServiceDB(t)
	ctx := context.Background()
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "d1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeDoc, Title: "Doc1", Path: ""})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "s1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeDocSection, ParentID: "d1", Title: "S1", Path: "Doc1 / S1"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "s2", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeDocSection, ParentID: "s1", Title: "S2", Path: "Doc1 / S1 / S2"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "n1", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "n1.go", Path: "n1.go"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "n2", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "n2.go", Path: "n2.go"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "n3", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "n3.go", Path: "n3.go"})
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "n4", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "n4.go", Path: "n4.go"})
	seedGraphViewSvcEdge(t, db, "n1", "s2", types.EdgeTypeImports, 3)
	seedGraphViewSvcEdge(t, db, "s2", "n2", types.EdgeTypeReferences, 1)
	seedGraphViewSvcEdge(t, db, "n2", "n3", types.EdgeTypeImports, 1)
	seedGraphViewSvcEdge(t, db, "n3", "n4", types.EdgeTypeReferences, 1)

	svc := newGraphViewSvcForTest(db)
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}

	idsOf := func(view *types.KnowledgeGraphLocalView) []string {
		ids := make([]string, 0, len(view.Nodes))
		for _, node := range view.Nodes {
			ids = append(ids, node.ID)
		}
		return ids
	}

	// Code-file center without a parent chain: each hop adds one ring.
	one, err := svc.GetLocalGraph(ctx, kb, "n1", 1)
	require.NoError(t, err)
	require.False(t, one.Truncated)
	require.ElementsMatch(t, []string{"n1", "s2"}, idsOf(one))
	require.EqualValues(t, 2, one.TotalNodeCount)
	require.EqualValues(t, 1, one.TotalEdgeCount)
	require.Len(t, one.Edges, 1)

	// depth 0 / missing falls back to one hop.
	fallback, err := svc.GetLocalGraph(ctx, kb, "n1", 0)
	require.NoError(t, err)
	require.ElementsMatch(t, idsOf(one), idsOf(fallback))

	two, err := svc.GetLocalGraph(ctx, kb, "n1", 2)
	require.NoError(t, err)
	require.NotNil(t, two.Center)
	require.Equal(t, "n1", two.Center.ID)
	require.False(t, two.Truncated)
	require.ElementsMatch(t, []string{"n1", "s2", "n2"}, idsOf(two))
	require.EqualValues(t, 3, two.TotalNodeCount)
	require.EqualValues(t, 2, two.TotalEdgeCount)
	require.Len(t, two.Edges, 2)
	require.EqualValues(t, 3, two.ReturnedNodeCount)

	// depth above the max clamps to two hops.
	clamped, err := svc.GetLocalGraph(ctx, kb, "n1", 5)
	require.NoError(t, err)
	require.ElementsMatch(t, idsOf(two), idsOf(clamped))

	// Section center keeps its parent chain at every depth and grows the ring.
	sectionOne, err := svc.GetLocalGraph(ctx, kb, "s2", 1)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"s2", "n1", "n2", "s1", "d1"}, idsOf(sectionOne))
	require.EqualValues(t, 2, sectionOne.TotalEdgeCount)

	sectionTwo, err := svc.GetLocalGraph(ctx, kb, "s2", 2)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"s2", "n1", "n2", "n3", "s1", "d1"}, idsOf(sectionTwo))
	require.EqualValues(t, 3, sectionTwo.TotalEdgeCount)
}

func TestKnowledgeGraphViewLocalDepthTwoTruncatesByHopThenWeight(t *testing.T) {
	db := setupGraphViewServiceDB(t)
	ctx := context.Background()
	seedGraphViewSvcNode(t, db, &types.KnowledgeNode{ID: "center", TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "", NodeType: types.NodeTypeCodeFile, Title: "Center", Path: "center.go"})
	nodes := make([]*types.KnowledgeNode, 0, 351)
	edges := make([]*types.KnowledgeEdge, 0, 350)
	for i := 0; i < 250; i++ {
		id := fmt.Sprintf("h-%03d", i)
		nodes = append(nodes, &types.KnowledgeNode{
			ID: id, TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "",
			NodeType: types.NodeTypeCodeFile, Title: id, Path: id + ".go", Metadata: types.JSON(`{}`),
		})
		edges = append(edges, &types.KnowledgeEdge{
			ID: uuid.NewString(), TenantID: 1, KnowledgeBaseID: "kb-1",
			FromNodeID: "center", ToNodeID: id, EdgeType: types.EdgeTypeImports, Weight: float64(i + 1),
		})
	}
	for i := 0; i < 100; i++ {
		id := fmt.Sprintf("t-%03d", i)
		nodes = append(nodes, &types.KnowledgeNode{
			ID: id, TenantID: 1, KnowledgeBaseID: "kb-1", KnowledgeID: "",
			NodeType: types.NodeTypeCodeFile, Title: id, Path: id + ".go", Metadata: types.JSON(`{}`),
		})
		edges = append(edges, &types.KnowledgeEdge{
			ID: uuid.NewString(), TenantID: 1, KnowledgeBaseID: "kb-1",
			FromNodeID: "h-000", ToNodeID: id, EdgeType: types.EdgeTypeReferences, Weight: float64(i + 1),
		})
	}
	require.NoError(t, db.CreateInBatches(nodes, 100).Error)
	require.NoError(t, db.CreateInBatches(edges, 100).Error)

	svc := newGraphViewSvcForTest(db)
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 1, GraphEnabled: true}
	view, err := svc.GetLocalGraph(ctx, kb, "center", 2)
	require.NoError(t, err)
	require.True(t, view.Truncated)
	require.EqualValues(t, 351, view.TotalNodeCount)
	require.EqualValues(t, 350, view.TotalEdgeCount)
	require.EqualValues(t, 300, view.ReturnedNodeCount)
	require.Len(t, view.Nodes, 300)
	require.Len(t, view.Edges, 299)
	kept := map[string]bool{}
	for _, node := range view.Nodes {
		kept[node.ID] = true
	}
	require.True(t, kept["h-249"])
	require.True(t, kept["h-000"])
	require.True(t, kept["t-099"])
	require.True(t, kept["t-051"])
	require.False(t, kept["t-050"])
	require.False(t, kept["t-000"])
}
