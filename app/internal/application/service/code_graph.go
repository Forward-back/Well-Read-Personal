package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"gaze/internal/engine"
	"gaze/internal/logger"
	"gaze/internal/types"
)

type codeImportRef struct {
	Specifier    string
	ResolvedPath string
	Reason       string
}

var (
	goImportBlockRE  = regexp.MustCompile(`(?ms)^\s*import\s*\((.*?)^\s*\)`)
	goImportSingleRE = regexp.MustCompile("(?m)^\\s*import\\s+(?:[\\w.]+\\s+)?[\"`]([^\"`]+)[\"`]")
	goImportSpecRE   = regexp.MustCompile("(?m)^\\s*(?:[A-Za-z_][\\w.]*\\s+)?[\"`]([^\"`]+)[\"`]")
	jsFromRE         = regexp.MustCompile(`(?m)\bfrom\s+['"]([^'"]+)['"]`)
	jsImportRE       = regexp.MustCompile(`(?m)\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)|\bimport\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	pyFromRE         = regexp.MustCompile(`(?m)^\s*from\s+([.\w]+)\s+import\s+`)
	pyImportRE       = regexp.MustCompile(`(?m)^\s*import\s+([.\w]+(?:\s*,\s*[.\w]+)*)`)
	symbolLineRE     = regexp.MustCompile(`^\s*(?:export\s+)?(?:func|type|class|def|function|const|let|var|struct|enum|trait|interface)\s+([A-Za-z_]\w*)`)
)

var codeResolveExts = []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".go", ".py", ".vue"}

// rebuildCodeSourceGraph builds code_file nodes, imports edges and card
// documents for one synced source. Cards are separate RAG docs; content docs
// are pushed by SyncCodeSource. The node/edge replace runs in one transaction.
// It returns the number of card pushes that failed (card failures mark the
// node card_sync_status=failed and never fail the sync itself).
func (s *knowledgeService) rebuildCodeSourceGraph(
	ctx context.Context,
	kb *types.KnowledgeBase,
	sourceKey, commit string,
	files []codeFile,
	knowledgeIDs map[string]string,
	onCardStage func(total int),
) (cardFailed int, err error) {
	if s.graphRepo == nil || s.ragEngine == nil || kb == nil || len(files) == 0 {
		return 0, nil
	}
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok || tenantID == 0 {
		return 0, nil
	}

	byPath := make(map[string]codeFile, len(files))
	for _, file := range files {
		byPath[file.RelPath] = file
	}
	module := findGoModule(files)

	type parsedFile struct {
		file       codeFile
		nodeID     string
		knowledge  string
		imports    []codeImportRef
		targets    []string
		specWeight map[string]float64
	}
	parsed := make([]parsedFile, 0, len(files))
	importedBy := make(map[string][]string)
	for _, file := range files {
		kid := knowledgeIDs[file.RelPath]
		if kid == "" {
			continue
		}
		pf := parsedFile{file: file, knowledge: kid, nodeID: "k:" + kid}
		pf.imports, pf.targets, pf.specWeight = parseCodeImports(file, byPath, module)
		parsed = append(parsed, pf)
	}

	// Build target node IDs and imported_by counts.
	targetNode := func(rel string) string {
		if kid := knowledgeIDs[rel]; kid != "" {
			return "k:" + kid
		}
		return ""
	}
	importedByCount := make(map[string]int)
	for _, pf := range parsed {
		seen := make(map[string]struct{})
		for _, target := range pf.targets {
			if target == pf.file.RelPath {
				continue
			}
			if _, ok := seen[target]; !ok {
				seen[target] = struct{}{}
				importedBy[target] = append(importedBy[target], pf.file.RelPath)
			}
		}
	}
	for target := range importedBy {
		importedByCount[target] = len(importedBy[target])
	}

	nodes := make([]*types.KnowledgeNode, 0, len(parsed))
	edges := make([]*types.KnowledgeEdge, 0)
	for _, pf := range parsed {
		symbols := collectCodeSymbols(pf.file.Content, pf.file.Language)
		unresolved := make([]types.UnresolvedImport, 0)
		resolved := make([]string, 0, len(pf.targets))
		for _, ref := range pf.imports {
			if ref.ResolvedPath == "" {
				unresolved = append(unresolved, types.UnresolvedImport{Specifier: ref.Specifier, Reason: ref.Reason})
			} else {
				resolved = append(resolved, ref.ResolvedPath)
			}
		}
		meta := map[string]any{
			"language":          pf.file.Language,
			"symbols":           symbols,
			"imports":           resolved,
			"unresolved":        unresolved,
			"imported_by":       importedBy[pf.file.RelPath],
			"imported_by_count": importedByCount[pf.file.RelPath],
			"source_key":        sourceKey,
			"commit":            commit,
		}
		rawMeta, _ := json.Marshal(meta)
		lineCount := len(strings.Split(strings.ReplaceAll(pf.file.Content, "\r\n", "\n"), "\n"))
		card := buildCodeCardText(pf.file, symbols, resolved, importedBy[pf.file.RelPath])
		nodes = append(nodes, &types.KnowledgeNode{
			ID:                pf.nodeID,
			TenantID:          tenantID,
			KnowledgeBaseID:   kb.ID,
			KnowledgeID:       pf.knowledge,
			NodeType:          types.NodeTypeCodeFile,
			Path:              pf.file.RelPath,
			Title:             pf.file.RelPath,
			ContentHash:       pf.file.Hash,
			SizeBytes:         int64(len(pf.file.Content)),
			LineCount:         lineCount,
			Metadata:          types.JSON(rawMeta),
			CardSummary:       card,
			CardSummarySource: types.CardSummarySourceHeuristic,
			GraphVersion:      1,
		})

		seen := make(map[string]struct{})
		for _, target := range pf.targets {
			to := targetNode(target)
			if to == "" || to == pf.nodeID {
				continue
			}
			if _, ok := seen[to]; ok {
				continue
			}
			seen[to] = struct{}{}
			weight := pf.specWeight[target]
			if weight <= 0 {
				weight = 1
			}
			edges = append(edges, &types.KnowledgeEdge{
				ID:              uuid.NewString(),
				TenantID:        tenantID,
				KnowledgeBaseID: kb.ID,
				FromNodeID:      pf.nodeID,
				ToNodeID:        to,
				EdgeType:        types.EdgeTypeImports,
				Weight:          weight,
			})
		}
	}

	kids := make([]string, 0, len(knowledgeIDs))
	for _, kid := range knowledgeIDs {
		kids = append(kids, kid)
	}
	prevNodes := make(map[string]*types.KnowledgeNode)
	if existing, listErr := s.graphRepo.ListNodesByKnowledgeIDs(ctx, tenantID, kids); listErr == nil {
		for _, node := range existing {
			if node != nil {
				prevNodes[node.ID] = node
			}
		}
	}
	if err := s.graphRepo.ReplaceGraph(ctx, tenantID, kb.ID, kids, nodes, edges); err != nil {
		return 0, fmt.Errorf("replace code graph: %w", err)
	}

	pendingNodes := make([]*types.KnowledgeNode, 0, len(nodes))
	for _, node := range nodes {
		if prev := prevNodes[node.ID]; prev != nil &&
			prev.ContentHash == node.ContentHash &&
			prev.CardSummary == node.CardSummary &&
			prev.CardSyncStatus == types.CardSyncStatusSynced {
			continue
		}
		pendingNodes = append(pendingNodes, node)
	}
	if onCardStage != nil {
		onCardStage(len(pendingNodes))
	}
	var cardWg sync.WaitGroup
	var failedMu sync.Mutex
	cardSem := make(chan struct{}, 4)
	for _, node := range pendingNodes {
		node := node
		cardWg.Add(1)
		cardSem <- struct{}{}
		go func() {
			defer cardWg.Done()
			defer func() { <-cardSem }()
			if err := s.pushNodeCard(ctx, kb.ID, node); err != nil {
				logger.Warnf(ctx, "[code-graph] push card %s failed: %v", node.ID, err)
				_ = s.graphRepo.UpdateCardSync(ctx, node.ID, types.CardSyncStatusFailed, err.Error())
				failedMu.Lock()
				cardFailed++
				failedMu.Unlock()
				return
			}
			_ = s.graphRepo.UpdateCardSync(ctx, node.ID, types.CardSyncStatusSynced, "")
		}()
	}
	cardWg.Wait()
	logger.Infof(ctx, "[code-graph] source=%s nodes=%d edges=%d card_failed=%d", sourceKey, len(nodes), len(edges), cardFailed)
	return cardFailed, nil
}

func (s *knowledgeService) pushNodeCard(ctx context.Context, kbID string, node *types.KnowledgeNode) error {
	if node == nil || strings.TrimSpace(node.CardSummary) == "" || s.ragEngine == nil {
		return nil
	}
	pushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	cardID := types.CardDocumentID(node.ID)
	chunk := engine.IngestChunk{ID: uuid.NewString(), ChunkIndex: 0, Content: node.CardSummary}
	return s.ragEngine.IngestDocument(
		pushCtx, kbID, cardID, node.Title, "md", node.CardSummary,
		[]engine.IngestChunk{chunk}, &engine.DocumentMetadata{
			DocTitle:        node.Title,
			DocumentKind:    "node_card",
			NodeID:          node.ID,
			NodeKind:        node.NodeType,
			ParentNodeID:    node.ParentID,
			KnowledgeID:     node.KnowledgeID,
			KnowledgeStatus: "normal",
		},
	)
}

func buildCodeCardText(file codeFile, symbols, imports, importedBy []string) string {
	var b strings.Builder
	b.WriteString(file.RelPath)
	b.WriteString("\n")
	b.WriteString(file.Language)
	b.WriteString(fmt.Sprintf(" · %d lines\n", len(strings.Split(strings.ReplaceAll(file.Content, "\r\n", "\n"), "\n"))))
	if len(symbols) > 0 {
		b.WriteString("symbols: ")
		b.WriteString(strings.Join(limitStrings(symbols, 6), ", "))
		b.WriteString("\n")
	}
	if len(imports) > 0 {
		b.WriteString("imports: ")
		b.WriteString(strings.Join(limitStrings(imports, 5), ", "))
		b.WriteString("\n")
	}
	if len(importedBy) > 0 {
		b.WriteString("imported by: ")
		b.WriteString(strings.Join(limitStrings(importedBy, 5), ", "))
	}
	return strings.TrimSpace(b.String())
}

func limitStrings(values []string, max int) []string {
	if len(values) <= max {
		return values
	}
	return values[:max]
}

func collectCodeSymbols(content, language string) []string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	patterns := symbolPatterns[language]
	out := make([]string, 0, 8)
	seen := map[string]struct{}{}
	for _, line := range lines {
		name := matchSymbol(line, patterns)
		if name == "" {
			if m := symbolLineRE.FindStringSubmatch(line); len(m) > 1 {
				name = m[1]
			}
		}
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
		if len(out) == 8 {
			break
		}
	}
	return out
}

func findGoModule(files []codeFile) string {
	dirs := make(map[string]struct{})
	for _, file := range files {
		dirs[filepath.Dir(file.AbsPath)] = struct{}{}
	}
	for dir := range dirs {
		for i := 0; i < 8; i++ {
			data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
			if err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "module ") {
						return strings.TrimSpace(strings.TrimPrefix(line, "module "))
					}
				}
				return ""
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

func parseCodeImports(file codeFile, byPath map[string]codeFile, module string) ([]codeImportRef, []string, map[string]float64) {
	switch file.Language {
	case "go":
		return parseGoImports(file, byPath, module)
	case "javascript", "typescript":
		return parseJSImports(file, byPath)
	case "python":
		return parsePythonImports(file, byPath)
	default:
		return nil, nil, nil
	}
}

func parseGoImports(file codeFile, byPath map[string]codeFile, module string) ([]codeImportRef, []string, map[string]float64) {
	refs := make([]codeImportRef, 0)
	targets := make([]string, 0)
	weights := make(map[string]float64)
	specs := make([]string, 0)
	for _, block := range goImportBlockRE.FindAllStringSubmatch(file.Content, -1) {
		for _, spec := range goImportSpecRE.FindAllStringSubmatch(block[1], -1) {
			if len(spec) > 1 {
				specs = append(specs, spec[1])
			}
		}
	}
	for _, single := range goImportSingleRE.FindAllStringSubmatch(file.Content, -1) {
		if len(single) > 1 {
			specs = append(specs, single[1])
		}
	}
	for _, spec := range specs {
		spec = strings.TrimSpace(spec)
		if spec == "" {
			continue
		}
		ref := codeImportRef{Specifier: spec}
		if module == "" || !strings.HasPrefix(spec, module+"/") {
			ref.Reason = "outside module or module unknown"
			refs = append(refs, ref)
			continue
		}
		dir := strings.TrimPrefix(spec, module+"/")
		matchesRel := make([]string, 0)
		for rel := range byPath {
			if path.Dir(rel) == dir {
				matchesRel = append(matchesRel, rel)
			}
		}
		if len(matchesRel) == 0 {
			ref.Reason = "package directory not indexed"
			refs = append(refs, ref)
			continue
		}
		sort.Strings(matchesRel)
		ref.ResolvedPath = matchesRel[0]
		refs = append(refs, ref)
		weight := 1.0 / float64(len(matchesRel))
		for _, rel := range matchesRel {
			targets = append(targets, rel)
			weights[rel] = weight
		}
	}
	return refs, targets, weights
}

func parseJSImports(file codeFile, byPath map[string]codeFile) ([]codeImportRef, []string, map[string]float64) {
	refs := make([]codeImportRef, 0)
	targets := make([]string, 0)
	weights := make(map[string]float64)
	specs := make([]string, 0)
	for _, m := range jsFromRE.FindAllStringSubmatch(file.Content, -1) {
		specs = append(specs, m[1])
	}
	for _, m := range jsImportRE.FindAllStringSubmatch(file.Content, -1) {
		specs = append(specs, m[1], m[2])
	}
	seen := map[string]struct{}{}
	for _, spec := range specs {
		spec = strings.TrimSpace(spec)
		if spec == "" {
			continue
		}
		if _, ok := seen[spec]; ok {
			continue
		}
		seen[spec] = struct{}{}
		ref := codeImportRef{Specifier: spec}
		if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") {
			ref.Reason = "non-relative import"
			refs = append(refs, ref)
			continue
		}
		target := resolveJSImport(file.RelPath, spec, byPath)
		if target == "" {
			ref.Reason = "target not indexed"
			refs = append(refs, ref)
			continue
		}
		ref.ResolvedPath = target
		refs = append(refs, ref)
		targets = append(targets, target)
		weights[target] = 1
	}
	return refs, targets, weights
}

func resolveJSImport(fromRel, spec string, byPath map[string]codeFile) string {
	base := path.Clean(path.Join(path.Dir(fromRel), spec))
	candidates := []string{base}
	ext := path.Ext(base)
	if ext == "" {
		for _, suffix := range codeResolveExts {
			candidates = append(candidates, base+suffix)
		}
		for _, suffix := range codeResolveExts {
			candidates = append(candidates, path.Join(base, "index"+suffix))
		}
	}
	for _, candidate := range candidates {
		if _, ok := byPath[candidate]; ok {
			return candidate
		}
	}
	return ""
}

func parsePythonImports(file codeFile, byPath map[string]codeFile) ([]codeImportRef, []string, map[string]float64) {
	refs := make([]codeImportRef, 0)
	targets := make([]string, 0)
	weights := make(map[string]float64)
	specs := make([]string, 0)
	for _, m := range pyFromRE.FindAllStringSubmatch(file.Content, -1) {
		specs = append(specs, m[1])
	}
	for _, m := range pyImportRE.FindAllStringSubmatch(file.Content, -1) {
		for _, part := range strings.Split(m[1], ",") {
			specs = append(specs, strings.TrimSpace(part))
		}
	}
	seen := map[string]struct{}{}
	for _, spec := range specs {
		if spec == "" {
			continue
		}
		if _, ok := seen[spec]; ok {
			continue
		}
		seen[spec] = struct{}{}
		ref := codeImportRef{Specifier: spec}
		target := resolvePythonImport(file.RelPath, spec, byPath)
		if target == "" {
			ref.Reason = "target not indexed"
			refs = append(refs, ref)
			continue
		}
		ref.ResolvedPath = target
		refs = append(refs, ref)
		targets = append(targets, target)
		weights[target] = 1
	}
	return refs, targets, weights
}

func resolvePythonImport(fromRel, spec string, byPath map[string]codeFile) string {
	if strings.HasPrefix(spec, ".") {
		dots := 0
		for dots < len(spec) && spec[dots] == '.' {
			dots++
		}
		rest := spec[dots:]
		base := path.Dir(fromRel)
		for i := 1; i < dots; i++ {
			base = path.Dir(base)
		}
		modulePath := strings.ReplaceAll(strings.TrimSpace(rest), ".", "/")
		if modulePath == "" {
			return ""
		}
		base = path.Join(base, modulePath)
		return resolvePythonPath(base, byPath)
	}
	modulePath := strings.ReplaceAll(strings.TrimSpace(spec), ".", "/")
	if modulePath == "" {
		return ""
	}
	return resolvePythonPath(modulePath, byPath)
}

func resolvePythonPath(base string, byPath map[string]codeFile) string {
	for _, candidate := range []string{base + ".py", path.Join(base, "__init__.py"), base} {
		if _, ok := byPath[candidate]; ok {
			return candidate
		}
	}
	return ""
}
