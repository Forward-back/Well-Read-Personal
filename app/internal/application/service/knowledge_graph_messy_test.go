package service

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/application/repository"
	"gaze/internal/engine"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type messyKBService struct {
	interfaces.KnowledgeBaseService
	kbs []*types.KnowledgeBase
}

func (f *messyKBService) GetKnowledgeBasesByIDsOnly(_ context.Context, ids []string) ([]*types.KnowledgeBase, error) {
	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	out := make([]*types.KnowledgeBase, 0, len(f.kbs))
	for _, kb := range f.kbs {
		if _, ok := wanted[kb.ID]; ok {
			out = append(out, kb)
		}
	}
	return out, nil
}

type messyGraphEngine struct {
	engine.GraphRAGEngine
	cards []*types.KnowledgeNode
}

func (f *messyGraphEngine) SearchNodes(
	_ context.Context, queries []string, kbIDs []string, opts engine.SearchOptions, topK int,
) ([]*types.SearchResult, error) {
	wantedKB := make(map[string]struct{}, len(kbIDs))
	for _, id := range kbIDs {
		wantedKB[id] = struct{}{}
	}
	wantedKind := make(map[string]struct{}, len(opts.NodeKinds))
	for _, kind := range opts.NodeKinds {
		wantedKind[kind] = struct{}{}
	}
	query := strings.ToLower(strings.Join(queries, " "))
	out := make([]*types.SearchResult, 0)
	for _, card := range f.cards {
		if _, ok := wantedKB[card.KnowledgeBaseID]; !ok {
			continue
		}
		if len(wantedKind) > 0 {
			if _, ok := wantedKind[card.NodeType]; !ok {
				continue
			}
		}
		score := 0.0
		text := strings.ToLower(card.Title + " " + card.CardSummary)
		for _, token := range strings.Fields(query) {
			if token != "" && strings.Contains(text, token) {
				score++
			}
		}
		if score == 0 {
			score = 0.1
		}
		out = append(out, &types.SearchResult{
			ID:              card.ID + "#card",
			NodeID:          card.ID,
			NodeKind:        card.NodeType,
			DocumentKind:    "node_card",
			KnowledgeID:     card.KnowledgeID,
			KnowledgeBaseID: card.KnowledgeBaseID,
			KnowledgeTitle:  card.Title,
			Content:         card.CardSummary,
			Score:           score,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if topK > 0 && len(out) > topK {
		out = out[:topK]
	}
	return out, nil
}

func TestMessyTestDocsBuildGraphAndRecall(t *testing.T) {
	testDocs := filepath.Join("..", "..", "..", "..", "data", "test-docs")
	docxPath := filepath.Join(testDocs, "021-【AI能力】大模型赋能“以旧换新”客服通话辅助场景.docx")
	pptxPath := filepath.Join(testDocs, "中小型便利店销售管理系统.pptx")
	if _, err := os.Stat(docxPath); err != nil {
		t.Skip("test docs not available")
	}
	docxText, err := extractDocxText(docxPath)
	if err != nil {
		t.Fatalf("extract docx: %v", err)
	}
	pptxText, err := extractPptxText(pptxPath)
	if err != nil {
		t.Fatalf("extract pptx: %v", err)
	}
	if strings.TrimSpace(docxText) == "" || strings.TrimSpace(pptxText) == "" {
		t.Skip("test docs have no extractable text")
	}

	db, err := gorm.Open(sqlite.Open("file:messy_graph?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&types.Knowledge{}, &types.Chunk{}, &types.KnowledgeNode{}, &types.KnowledgeEdge{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	kbRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	graphRepo := repository.NewKnowledgeGraphRepository(db)
	docGraph := &documentVersionService{
		repo:          repository.NewDocumentVersionRepository(db),
		chunkRepo:     chunkRepo,
		knowledgeRepo: kbRepo,
		graphRepo:     graphRepo,
	}

	tenantID := uint64(7)
	kbID := "kb-messy-recall"
	docs := []struct {
		id, title, text string
	}{
		{"doc-messy-a", "产品汇报", docxText},
		{"doc-messy-b", "系统操作手册", pptxText},
	}
	for i, doc := range docs {
		content := messyMarkdown(doc.title, doc.text, i)
		if !strings.Contains(content, "[[") {
			t.Fatalf("messy content %s has no wiki reference", doc.id)
		}
		if err := kbRepo.CreateKnowledge(ctx, &types.Knowledge{
			ID:              doc.id,
			TenantID:        tenantID,
			KnowledgeBaseID: kbID,
			Type:            types.KnowledgeTypeManual,
			Title:           doc.title,
			Description:     doc.title,
			FileName:        doc.title + ".md",
			FileType:        "md",
			ParseStatus:     types.ParseStatusCompleted,
			EnableStatus:    "enabled",
			CreatedAt:       time.Now(),
			UpdatedAt:       time.Now(),
		}); err != nil {
			t.Fatalf("seed knowledge %s: %v", doc.id, err)
		}
		chunks := chunksFromMarkdown(doc.id, kbID, tenantID, content)
		if err := chunkRepo.CreateChunks(ctx, chunks); err != nil {
			t.Fatalf("seed chunks %s: %v", doc.id, err)
		}
		if err := docGraph.RebuildDocumentGraph(ctx, tenantID, kbID, doc.id); err != nil {
			t.Fatalf("build graph %s: %v", doc.id, err)
		}
	}
	// Rebuild the first document after the second exists so the wiki reference
	// [[系统操作手册]] can resolve to a real target node.
	if err := docGraph.RebuildDocumentGraph(ctx, tenantID, kbID, docs[0].id); err != nil {
		t.Fatalf("rebuild graph for reference: %v", err)
	}
	nodes, err := graphRepo.ListNodesByKnowledgeBase(ctx, tenantID, kbID, "")
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	nodeIDsA := make([]string, 0)
	for _, node := range nodes {
		if node.KnowledgeID == docs[0].id {
			nodeIDsA = append(nodeIDsA, node.ID)
		}
	}
	refEdges, _ := graphRepo.ListEdgesFrom(ctx, tenantID, nodeIDsA, []string{types.EdgeTypeReferences})
	if len(refEdges) == 0 {
		t.Fatal("expected a resolved wiki reference edge")
	}
	if len(nodes) < 4 {
		t.Fatalf("expected doc and section nodes, got %d", len(nodes))
	}
	seenPath := make(map[string]struct{})
	for _, node := range nodes {
		key := node.KnowledgeID + "\x00" + node.Path
		if _, exists := seenPath[key]; exists {
			t.Fatalf("duplicate section path survived: %s", key)
		}
		seenPath[key] = struct{}{}
		if node.CardSummary == "" {
			t.Fatalf("node %s has no card summary", node.ID)
		}
	}

	kbSvc := &messyKBService{kbs: []*types.KnowledgeBase{{
		ID: kbID, TenantID: tenantID, Type: types.KnowledgeBaseTypeDocument,
		GraphEnabled: true, CardCoarseEnabled: true,
	}}}
	recall := NewKnowledgeGraphRecallService(graphRepo, kbSvc, &messyGraphEngine{cards: nodes})
	plan, err := recall.Prepare(ctx, types.GraphRecallScope{
		TenantID:         tenantID,
		KnowledgeBaseIDs: []string{kbID},
		DocumentIDs:      []string{"doc-messy-a"},
	}, []string{"产品"}, 8)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if plan == nil || plan.Degraded != "" {
		t.Fatalf("expected graph plan, got %+v", plan)
	}
	if len(plan.DocumentIDs) == 0 {
		t.Fatal("expected document ids from card recall")
	}
	for _, id := range plan.DocumentIDs {
		if id != "doc-messy-a" {
			t.Fatalf("document scope leaked: %s", id)
		}
	}
	if len(plan.ContextBlocks) == 0 {
		t.Fatal("expected compact card context")
	}

	kbSvc.kbs[0].GraphEnabled = false
	disabled, err := recall.Prepare(ctx, types.GraphRecallScope{
		TenantID: tenantID, KnowledgeBaseIDs: []string{kbID},
	}, []string{"产品"}, 8)
	if err != nil {
		t.Fatalf("prepare disabled: %v", err)
	}
	if disabled == nil || disabled.Degraded == "" {
		t.Fatal("expected degraded plan when graph is disabled")
	}
}

func messyMarkdown(title, text string, ordinal int) string {
	paras := splitParagraphs(text)
	if len(paras) > 120 {
		paras = paras[:120]
	}
	var b strings.Builder
	b.WriteString("# " + title + "\n")
	b.WriteString("## 概述\n")
	ref := "[[系统操作手册]]"
	if ordinal%2 == 1 {
		ref = "[[产品汇报]]"
	}
	for i, para := range paras {
		if i%5 == 0 {
			// Deliberately duplicate headings; the graph must keep paths unique.
			b.WriteString("## 注意事项\n")
		}
		if i%7 == 0 {
			b.WriteString("#### 细节\n")
		}
		b.WriteString(para)
		b.WriteString("\n")
		if i == len(paras)/2 {
			b.WriteString("参见 " + ref + "\n")
		}
	}
	return b.String()
}

func splitParagraphs(text string) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func chunksFromMarkdown(docID, kbID string, tenantID uint64, markdown string) []*types.Chunk {
	lines := strings.Split(markdown, "\n")
	out := make([]*types.Chunk, 0)
	for start := 0; start < len(lines); start += 4 {
		end := start + 4
		if end > len(lines) {
			end = len(lines)
		}
		content := strings.Join(lines[start:end], "\n")
		if strings.TrimSpace(content) == "" {
			continue
		}
		out = append(out, &types.Chunk{
			ID:              uuid.NewString(),
			TenantID:        tenantID,
			KnowledgeID:     docID,
			KnowledgeBaseID: kbID,
			Content:         content,
			ChunkIndex:      len(out),
			ChunkType:       types.ChunkTypeText,
			IsEnabled:       true,
			IndexStatus:     "ready",
			StartAt:         start,
			EndAt:           end - 1,
			CreatedAt:       time.Now(),
			UpdatedAt:       time.Now(),
		})
	}
	return out
}

func extractDocxText(path string) (string, error) {
	return extractZipXMLText(path, "word/document.xml")
}

func extractPptxText(path string) (string, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	names := make([]string, 0)
	for _, file := range reader.File {
		if strings.HasPrefix(file.Name, "ppt/slides/slide") && strings.HasSuffix(file.Name, ".xml") {
			names = append(names, file.Name)
		}
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		file, err := reader.Open(name)
		if err != nil {
			return "", err
		}
		if err := decodeXMLText(file, "t", "p", &b); err != nil {
			file.Close()
			return "", err
		}
		file.Close()
	}
	return b.String(), nil
}

func extractZipXMLText(path, entry string) (string, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.Name != entry {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		var b strings.Builder
		if err := decodeXMLText(rc, "t", "p", &b); err != nil {
			return "", err
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("entry %s not found", entry)
}

func decodeXMLText(reader io.Reader, textTag, paragraphTag string, out *strings.Builder) error {
	decoder := xml.NewDecoder(reader)
	inText := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			if value.Name.Local == textTag {
				inText = true
			}
		case xml.EndElement:
			if value.Name.Local == textTag {
				inText = false
			}
			if value.Name.Local == paragraphTag {
				out.WriteString("\n")
			}
		case xml.CharData:
			if inText {
				out.Write(value)
			}
		}
	}
}
