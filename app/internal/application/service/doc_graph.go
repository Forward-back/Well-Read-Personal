package service

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"gaze/internal/engine"
	"gaze/internal/logger"
	"gaze/internal/types"
)

var (
	wikiRefRE    = regexp.MustCompile(`\[\[([^\]|#]+)(?:#([^\]|]+))?\]\]`)
	docHeadingRE = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.+?)(?:\s+#+)?\s*$`)
)

type docSectionDraft struct {
	nodeID     string
	path       string
	title      string
	level      int
	content    strings.Builder
	chunkIndex []int
	parentID   string
}

// rebuildDocumentGraph builds the doc container node, section nodes, contains
// and wiki-reference edges, updates chunk graph metadata, and pushes content
// plus card documents. It is best-effort: callers log failures and keep the
// document usable without graph data.
func (s *documentVersionService) rebuildDocumentGraph(
	ctx context.Context, tenantID uint64, kbID, knowledgeID string,
) error {
	if s == nil || s.graphRepo == nil || s.chunkRepo == nil || s.knowledgeRepo == nil {
		return nil
	}
	knowledge, err := s.knowledgeRepo.GetKnowledgeByID(ctx, tenantID, knowledgeID)
	if err != nil || knowledge == nil {
		return err
	}
	chunks, err := s.chunkRepo.ListChunksByKnowledgeID(ctx, tenantID, knowledgeID)
	if err != nil {
		return err
	}
	if len(chunks) == 0 {
		if _, err := s.graphRepo.DeleteByKnowledge(ctx, tenantID, knowledgeID); err != nil {
			return err
		}
		return nil
	}
	sort.SliceStable(chunks, func(i, j int) bool { return chunks[i].ChunkIndex < chunks[j].ChunkIndex })
	// Disabled chunks are user-removed content: they must not feed section
	// text, cards or graph bindings.
	enabledChunks := make([]*types.Chunk, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk != nil && chunk.IsEnabled {
			enabledChunks = append(enabledChunks, chunk)
		}
	}
	chunks = enabledChunks

	docNodeID := "d:" + knowledgeID
	docNode := &types.KnowledgeNode{
		ID:                docNodeID,
		TenantID:          tenantID,
		KnowledgeBaseID:   kbID,
		KnowledgeID:       knowledgeID,
		NodeType:          types.NodeTypeDoc,
		Path:              knowledge.FolderPath,
		Title:             knowledge.Title,
		ContentHash:       contentHashOfChunks(chunks),
		CardSummarySource: types.CardSummarySourceHeuristic,
		GraphVersion:      1,
	}
	var sections []*docSectionDraft
	var current *docSectionDraft
	stack := make([]*docSectionDraft, 0)
	pathSeen := make(map[string]int)
	ordinal := 0
	fenceMarker := ""
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		for _, line := range strings.Split(chunk.Content, "\n") {
			trimmed := strings.TrimSpace(line)
			fenceLine := false
			if fenceMarker != "" {
				fenceLine = strings.HasPrefix(trimmed, fenceMarker)
				if fenceLine {
					fenceMarker = ""
				}
			} else if strings.HasPrefix(trimmed, "```") {
				fenceMarker = "```"
				fenceLine = true
			} else if strings.HasPrefix(trimmed, "~~~") {
				fenceMarker = "~~~"
				fenceLine = true
			}
			if !fenceLine && fenceMarker == "" {
				if match := docHeadingRE.FindStringSubmatch(line); len(match) == 3 {
					level := len(match[1])
					title := strings.TrimSpace(match[2])
					for len(stack) > 0 && stack[len(stack)-1].level >= level {
						stack = stack[:len(stack)-1]
					}
					parentID := docNodeID
					parentPath := ""
					if len(stack) > 0 {
						parentID = stack[len(stack)-1].nodeID
						parentPath = stack[len(stack)-1].path
					}
					ordinal++
					path := title
					if parentPath != "" {
						path = parentPath + " > " + title
					}
					pathSeen[path]++
					if pathSeen[path] > 1 {
						path = fmt.Sprintf("%s #%d", path, pathSeen[path])
					}
					key := shortSectionKey(path, ordinal)
					current = &docSectionDraft{
						nodeID:   fmt.Sprintf("s:%s:%s", knowledgeID, key),
						path:     path,
						title:    title,
						level:    level,
						parentID: parentID,
					}
					current.content.WriteString(line)
					current.content.WriteString("\n")
					sections = append(sections, current)
					stack = append(stack, current)
					continue
				}
			}
			if current == nil {
				ordinal++
				introPath := knowledge.Title
				pathSeen[introPath]++
				if pathSeen[introPath] > 1 {
					introPath = fmt.Sprintf("%s #%d", introPath, pathSeen[introPath])
				}
				current = &docSectionDraft{
					nodeID:   fmt.Sprintf("s:%s:%s", knowledgeID, shortSectionKey(introPath, ordinal)),
					path:     introPath,
					title:    knowledge.Title,
					level:    0,
					parentID: docNodeID,
				}
				sections = append(sections, current)
			}
			current.content.WriteString(line)
			current.content.WriteString("\n")
		}
		current.chunkIndex = append(current.chunkIndex, chunk.ChunkIndex)
	}

	if len(sections) == 0 {
		ordinal++
		fallback := &docSectionDraft{
			nodeID:   fmt.Sprintf("s:%s:%s", knowledgeID, shortSectionKey(knowledge.Title, ordinal)),
			path:     knowledge.Title,
			title:    knowledge.Title,
			parentID: docNodeID,
		}
		for _, chunk := range chunks {
			fallback.content.WriteString(chunk.Content)
			fallback.content.WriteString("\n")
			fallback.chunkIndex = append(fallback.chunkIndex, chunk.ChunkIndex)
		}
		sections = append(sections, fallback)
	}

	nodes := make([]*types.KnowledgeNode, 0, len(sections)+1)
	docBody := strings.TrimSpace(knowledge.Description)
	if docBody == "" && len(sections) > 0 {
		docBody = strings.TrimSpace(sections[0].content.String())
	}
	docNode.SizeBytes = int64(len(docBody))
	docNode.CardSummary = cardText(knowledge.Title, docBody, 400)
	nodes = append(nodes, docNode)
	edges := make([]*types.KnowledgeEdge, 0, len(sections))
	for _, section := range sections {
		body := strings.TrimSpace(section.content.String())
		nodes = append(nodes, &types.KnowledgeNode{
			ID:                section.nodeID,
			TenantID:          tenantID,
			KnowledgeBaseID:   kbID,
			KnowledgeID:       knowledgeID,
			NodeType:          types.NodeTypeDocSection,
			ParentID:          section.parentID,
			Path:              section.path,
			Title:             section.title,
			ContentHash:       sha1Hex(body),
			SizeBytes:         int64(len(body)),
			CardSummary:       cardText(section.path, body, 300),
			CardSummarySource: types.CardSummarySourceHeuristic,
			GraphVersion:      1,
		})
		edges = append(edges, &types.KnowledgeEdge{
			ID:              uuid.NewString(),
			TenantID:        tenantID,
			KnowledgeBaseID: kbID,
			FromNodeID:      docNodeID,
			ToNodeID:        section.nodeID,
			EdgeType:        types.EdgeTypeContains,
			Weight:          1,
		})
		if section.parentID != docNodeID {
			edges = append(edges, &types.KnowledgeEdge{
				ID:              uuid.NewString(),
				TenantID:        tenantID,
				KnowledgeBaseID: kbID,
				FromNodeID:      section.parentID,
				ToNodeID:        section.nodeID,
				EdgeType:        types.EdgeTypeContains,
				Weight:          1,
			})
		}
	}

	allKnowledgeIDs := []string{knowledgeID}
	prevNodes := make(map[string]*types.KnowledgeNode)
	if existing, listErr := s.graphRepo.ListNodesByKnowledgeIDs(ctx, tenantID, allKnowledgeIDs); listErr == nil {
		for _, node := range existing {
			if node != nil {
				prevNodes[node.ID] = node
			}
		}
	}
	if err := s.graphRepo.ReplaceNodes(ctx, tenantID, kbID, allKnowledgeIDs, nodes); err != nil {
		return fmt.Errorf("replace document nodes: %w", err)
	}
	nodeIDs := make([]string, 0, len(nodes))
	for _, node := range nodes {
		nodeIDs = append(nodeIDs, node.ID)
	}

	// Resolve wiki references against the current KB node set (including the
	// nodes just inserted). A document title wins over a section with the same
	// title (the first heading often repeats the document title); remaining
	// same-title ambiguity is skipped, never guessed.
	refEdges := make([]*types.KnowledgeEdge, 0)
	if kbNodes, err := s.graphRepo.ListNodesByKnowledgeBase(ctx, tenantID, kbID, ""); err == nil {
		docTargets := make(map[string]string)
		otherTargets := make(map[string]string)
		putUnique := func(targets map[string]string, key, id string) {
			if existing, ok := targets[key]; ok && existing != id {
				targets[key] = ""
				return
			}
			targets[key] = id
		}
		for _, node := range kbNodes {
			if node == nil {
				continue
			}
			for _, key := range []string{node.Title, node.Path} {
				key = strings.ToLower(strings.TrimSpace(key))
				if key == "" {
					continue
				}
				if node.NodeType == types.NodeTypeDoc {
					putUnique(docTargets, key, node.ID)
				} else {
					putUnique(otherTargets, key, node.ID)
				}
			}
		}
		targets := make(map[string]string, len(docTargets)+len(otherTargets))
		for key, id := range otherTargets {
			targets[key] = id
		}
		for key, id := range docTargets {
			if id == "" {
				continue
			}
			targets[key] = id
		}
		for _, section := range sections {
			for _, match := range wikiRefRE.FindAllStringSubmatch(section.content.String(), -1) {
				targetName := strings.ToLower(strings.TrimSpace(match[1]))
				targetID := targets[targetName]
				if targetID == "" {
					if sub := strings.ToLower(strings.TrimSpace(match[2])); sub != "" {
						targetID = targets[targetName+" > "+sub]
					}
				}
				if targetID == "" || targetID == section.nodeID {
					continue
				}
				refEdges = append(refEdges, &types.KnowledgeEdge{
					ID:              uuid.NewString(),
					TenantID:        tenantID,
					KnowledgeBaseID: kbID,
					FromNodeID:      section.nodeID,
					ToNodeID:        targetID,
					EdgeType:        types.EdgeTypeReferences,
					Weight:          1,
					RawSpecifier:    match[0],
				})
			}
		}
	}
	if err := s.graphRepo.ReplaceEdgesFrom(ctx, tenantID, nodeIDs, append(edges, refEdges...)); err != nil {
		return fmt.Errorf("replace document edges: %w", err)
	}

	// Bind chunks to the section that contains them so RAG node filters work.
	sectionByChunkIndex := make(map[int]string)
	for _, section := range sections {
		for _, index := range section.chunkIndex {
			sectionByChunkIndex[index] = section.nodeID
		}
	}
	changed := false
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		sectionID := sectionByChunkIndex[chunk.ChunkIndex]
		if sectionID == "" {
			continue
		}
		if mergeChunkGraphBinding(chunk, docNodeID, sectionID) {
			if err := s.chunkRepo.UpdateChunkMetadata(
				ctx, chunk.TenantID, chunk.ID, chunk.Metadata,
			); err != nil {
				logger.Warnf(ctx, "[doc-graph] update chunk %s failed: %v", chunk.ID, err)
				continue
			}
			changed = true
		}
	}
	if changed && s.ragEngine != nil {
		s.pushDocumentContent(ctx, kbID, knowledge, chunks)
	}

	// Card pushes can sit behind slow embedding calls; they only affect coarse
	// recall, so finish them after returning. Callers that rebuild several
	// documents (restore + sibling sweep) would otherwise serialize minutes of
	// card ingestion.
	go s.pushNodeCards(ctx, kbID, nodes, prevNodes)
	logger.Infof(ctx, "[doc-graph] knowledge=%s nodes=%d edges=%d refs=%d", knowledgeID, len(nodes), len(edges), len(refEdges))
	return nil
}

// pushNodeCards updates card documents for changed nodes with bounded
// concurrency. The context is detached from the caller so a finished request
// or worker does not cancel the pushes; a 5-minute cap bounds a stuck RAG.
func (s *documentVersionService) pushNodeCards(
	ctx context.Context, kbID string, nodes []*types.KnowledgeNode, prevNodes map[string]*types.KnowledgeNode,
) {
	if s == nil || s.ragEngine == nil || s.graphRepo == nil {
		return
	}
	pushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
	defer cancel()
	var cardWg sync.WaitGroup
	cardSem := make(chan struct{}, 4)
	for _, node := range nodes {
		if prev := prevNodes[node.ID]; prev != nil &&
			prev.ContentHash == node.ContentHash &&
			prev.CardSummary == node.CardSummary &&
			prev.CardSyncStatus == types.CardSyncStatusSynced {
			continue
		}
		node := node
		cardWg.Add(1)
		cardSem <- struct{}{}
		go func() {
			defer cardWg.Done()
			defer func() { <-cardSem }()
			if err := s.pushCardDocument(pushCtx, kbID, node); err != nil {
				_ = s.graphRepo.UpdateCardSync(pushCtx, node.ID, types.CardSyncStatusFailed, err.Error())
				return
			}
			_ = s.graphRepo.UpdateCardSync(pushCtx, node.ID, types.CardSyncStatusSynced, "")
		}()
	}
	cardWg.Wait()
}

func (s *documentVersionService) pushDocumentContent(
	ctx context.Context, kbID string, knowledge *types.Knowledge, chunks []*types.Chunk,
) {
	if s.ragEngine == nil || knowledge == nil {
		return
	}
	pushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	var body strings.Builder
	for _, chunk := range chunks {
		if chunk != nil {
			body.WriteString(chunk.Content)
			body.WriteString("\n")
		}
	}
	meta := &engine.DocumentMetadata{
		DocTitle:        knowledge.Title,
		DocumentKind:    "content",
		NodeID:          "d:" + knowledge.ID,
		NodeKind:        types.NodeTypeDoc,
		KnowledgeID:     knowledge.ID,
		KnowledgeStatus: "normal",
	}
	if err := s.ragEngine.IngestDocument(pushCtx, kbID, knowledge.ID, knowledge.FileName,
		knowledge.FileType, body.String(), toEngineIngestChunks(chunks), meta); err != nil {
		logger.Warnf(ctx, "[doc-graph] re-ingest content %s failed: %v", knowledge.ID, err)
	}
}

func (s *documentVersionService) pushCardDocument(ctx context.Context, kbID string, node *types.KnowledgeNode) error {
	if node == nil || strings.TrimSpace(node.CardSummary) == "" || s.ragEngine == nil {
		return nil
	}
	pushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	cardID := types.CardDocumentID(node.ID)
	return s.ragEngine.IngestDocument(pushCtx, kbID, cardID, node.Title, "md", node.CardSummary,
		[]engine.IngestChunk{{ID: uuid.NewString(), ChunkIndex: 0, Content: node.CardSummary}},
		&engine.DocumentMetadata{
			DocTitle:        node.Title,
			DocumentKind:    "node_card",
			NodeID:          node.ID,
			NodeKind:        node.NodeType,
			ParentNodeID:    node.ParentID,
			KnowledgeID:     node.KnowledgeID,
			KnowledgeStatus: "normal",
		})
}

func shortSectionKey(path string, ordinal int) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s#%d", path, ordinal)))
	return hex.EncodeToString(sum[:8])
}

func sha1Hex(text string) string {
	sum := sha1.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

func truncateUTF8(text string, max int) string {
	if max <= 0 || len(text) <= max {
		return text
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

func contentHashOfChunks(chunks []*types.Chunk) string {
	h := sha256.New()
	for _, chunk := range chunks {
		if chunk != nil {
			h.Write([]byte(chunk.Content))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func cardText(title, body string, max int) string {
	body = normalizeCardBody(title, body)
	if max > 0 {
		body = truncateCardLines(body, max)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return title
	}
	if title == "" {
		return body
	}
	return title + "\n" + body
}

// normalizeCardBody trims trailing whitespace, collapses blank lines and drops
// leading heading lines that only repeat the card title (the title is already
// stored separately as the card header).
func normalizeCardBody(title, body string) string {
	if body == "" {
		return ""
	}
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	lines := make([]string, 0, 16)
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			if len(lines) == 0 || lines[len(lines)-1] == "" {
				continue
			}
			lines = append(lines, "")
			continue
		}
		lines = append(lines, line)
	}
	keys := cardTitleKeys(title)
	for len(lines) > 0 {
		line := strings.TrimSpace(lines[0])
		if !strings.HasPrefix(line, "#") {
			break
		}
		heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
		if !keys[normalizeCardLineKey(heading)] {
			break
		}
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func cardTitleKeys(title string) map[string]bool {
	keys := map[string]bool{}
	add := func(value string) {
		if key := normalizeCardLineKey(value); key != "" {
			keys[key] = true
		}
	}
	add(title)
	parts := strings.FieldsFunc(title, func(r rune) bool { return r == '>' || r == '›' })
	for _, part := range parts {
		add(part)
	}
	if len(parts) == 1 {
		for _, part := range strings.Split(title, " / ") {
			add(part)
		}
	}
	return keys
}

func normalizeCardLineKey(value string) string {
	value = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(value), "#"))
	value = strings.Join(strings.Fields(strings.ToLower(value)), " ")
	return strings.TrimSuffix(value, ".md")
}

// truncateCardLines cuts on line boundaries so cards never end mid-line, and
// trims a trailing markdown table header that lost its data rows.
func truncateCardLines(body string, max int) string {
	if max <= 0 || len(body) <= max {
		return dropDanglingTableTail(body)
	}
	lines := strings.Split(body, "\n")
	kept := make([]string, 0, len(lines))
	used := 0
	for _, line := range lines {
		need := len(line)
		if len(kept) > 0 {
			need++
		}
		if used+need > max {
			if len(kept) == 0 {
				kept = append(kept, truncateUTF8(line, max))
			}
			break
		}
		kept = append(kept, line)
		used += need
	}
	return dropDanglingTableTail(strings.Join(kept, "\n"))
}

func dropDanglingTableTail(text string) string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 {
		if !strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "|") {
			return strings.Join(lines, "\n")
		}
		start := len(lines) - 1
		for start > 0 && strings.HasPrefix(strings.TrimSpace(lines[start-1]), "|") {
			start--
		}
		block := lines[start:]
		if len(block) >= 3 && isCardTableSeparator(block[1]) {
			return strings.Join(lines, "\n")
		}
		lines = lines[:start]
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
	}
	return ""
}

func isCardTableSeparator(line string) bool {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "|") || !strings.Contains(line, "-") {
		return false
	}
	for _, r := range line {
		switch r {
		case '|', '-', ':', ' ', '\t':
		default:
			return false
		}
	}
	return true
}

func mergeChunkGraphBinding(chunk *types.Chunk, docNodeID, sectionID string) bool {
	if chunk == nil || sectionID == "" {
		return false
	}
	meta := map[string]any{}
	if len(chunk.Metadata) > 0 {
		_ = json.Unmarshal(chunk.Metadata, &meta)
	}
	changed := false
	if meta["node_id"] != sectionID {
		meta["node_id"] = sectionID
		changed = true
	}
	if meta["node_kind"] != types.NodeTypeDocSection {
		meta["node_kind"] = types.NodeTypeDocSection
		changed = true
	}
	if meta["section_id"] != sectionID {
		meta["section_id"] = sectionID
		changed = true
	}
	if meta["doc_node_id"] != docNodeID {
		meta["doc_node_id"] = docNodeID
		changed = true
	}
	if !changed {
		return false
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return false
	}
	chunk.Metadata = types.JSON(raw)
	return true
}
