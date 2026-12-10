package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"gaze/internal/engine"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

const (
	graphRecallPerPool  = 4
	graphRecallMaxNodes = 16
	graphRecallBlockMax = 1200
)

type knowledgeGraphRecallService struct {
	graphRepo interfaces.KnowledgeGraphRepository
	kbService interfaces.KnowledgeBaseService
	ragEngine engine.RAGEngine
}

// NewKnowledgeGraphRecallService creates the shared card/graph recall planner.
func NewKnowledgeGraphRecallService(
	graphRepo interfaces.KnowledgeGraphRepository,
	kbService interfaces.KnowledgeBaseService,
	ragEngine engine.RAGEngine,
) interfaces.KnowledgeGraphRecallService {
	return &knowledgeGraphRecallService{graphRepo: graphRepo, kbService: kbService, ragEngine: ragEngine}
}

func (s *knowledgeGraphRecallService) Prepare(
	ctx context.Context, scope types.GraphRecallScope, queries []string, maxCandidates int,
) (*types.GraphRecallPlan, error) {
	if s == nil || s.graphRepo == nil || s.kbService == nil || s.ragEngine == nil ||
		len(scope.KnowledgeBaseIDs) == 0 || len(queries) == 0 {
		return &types.GraphRecallPlan{Degraded: "missing_scope"}, nil
	}
	graphEngine, ok := s.ragEngine.(engine.GraphRAGEngine)
	if !ok {
		return &types.GraphRecallPlan{Degraded: "graph_engine_unavailable"}, nil
	}
	kbs, err := s.kbService.GetKnowledgeBasesByIDsOnly(ctx, scope.KnowledgeBaseIDs)
	if err != nil {
		return &types.GraphRecallPlan{Degraded: "kb_lookup_failed"}, err
	}
	enabled := make(map[string]bool, len(kbs))
	for _, kb := range kbs {
		if kb == nil || (scope.TenantID != 0 && kb.TenantID != scope.TenantID) {
			continue
		}
		if kb.GraphEnabled && kb.CardCoarseEnabled && kb.Type != types.KnowledgeBaseTypeFAQ {
			enabled[kb.ID] = true
		}
	}
	if len(enabled) == 0 {
		return &types.GraphRecallPlan{Degraded: "graph_disabled"}, nil
	}
	kbIDs := make([]string, 0, len(enabled))
	for id := range enabled {
		kbIDs = append(kbIDs, id)
	}
	allowedDocs := make(map[string]struct{}, len(scope.DocumentIDs))
	for _, id := range scope.DocumentIDs {
		if strings.TrimSpace(id) != "" {
			allowedDocs[id] = struct{}{}
		}
	}
	if maxCandidates <= 0 {
		maxCandidates = graphRecallMaxNodes
	}
	if maxCandidates > graphRecallMaxNodes {
		maxCandidates = graphRecallMaxNodes
	}

	pools := [][]string{
		{types.NodeTypeCodeFile},
		{types.NodeTypeDoc, types.NodeTypeDocSection},
	}
	results := make([][]*types.SearchResult, len(pools))
	var wg sync.WaitGroup
	for i, kinds := range pools {
		i, kinds := i, kinds
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, searchErr := graphEngine.SearchNodes(ctx, queries, kbIDs, engine.SearchOptions{
				DocumentKinds: []string{"node_card"},
				NodeKinds:     kinds,
			}, graphRecallPerPool)
			if searchErr != nil {
				logger.Warnf(ctx, "[graph-recall] card pool %v failed: %v", kinds, searchErr)
				return
			}
			results[i] = rows
		}()
	}
	wg.Wait()

	nodeIDs := make([]string, 0, maxCandidates)
	seenNodes := make(map[string]struct{}, maxCandidates)
	for _, rows := range results {
		for _, row := range rows {
			if row == nil || row.NodeID == "" {
				continue
			}
			if _, ok := seenNodes[row.NodeID]; ok {
				continue
			}
			seenNodes[row.NodeID] = struct{}{}
			nodeIDs = append(nodeIDs, row.NodeID)
			if len(nodeIDs) >= maxCandidates {
				break
			}
		}
		if len(nodeIDs) >= maxCandidates {
			break
		}
	}
	if len(nodeIDs) == 0 {
		return &types.GraphRecallPlan{Degraded: "no_card_hits"}, nil
	}

	tenantID := scope.TenantID
	if tenantID == 0 {
		for _, kb := range kbs {
			if kb != nil && enabled[kb.ID] {
				tenantID = kb.TenantID
				break
			}
		}
	}
	edges, _ := s.graphRepo.ListEdgesFrom(ctx, tenantID, nodeIDs,
		[]string{types.EdgeTypeImports, types.EdgeTypeContains, types.EdgeTypeReferences})
	incoming, _ := s.graphRepo.ListEdgesTo(ctx, tenantID, nodeIDs,
		[]string{types.EdgeTypeImports, types.EdgeTypeReferences})
	for _, edge := range append(edges, incoming...) {
		if edge == nil || len(nodeIDs) >= maxCandidates {
			break
		}
		candidate := edge.ToNodeID
		if _, ok := seenNodes[candidate]; ok {
			candidate = edge.FromNodeID
		}
		if candidate == "" {
			continue
		}
		if _, ok := seenNodes[candidate]; ok {
			continue
		}
		seenNodes[candidate] = struct{}{}
		nodeIDs = append(nodeIDs, candidate)
	}

	nodes, err := s.graphRepo.ListNodesByIDs(ctx, tenantID, nodeIDs)
	if err != nil {
		return &types.GraphRecallPlan{Degraded: "node_lookup_failed"}, err
	}
	byID := make(map[string]*types.KnowledgeNode, len(nodes))
	docIDs := make([]string, 0, len(nodes))
	seenDocs := make(map[string]struct{})
	blocks := make([]types.GraphRecallBlock, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || !enabled[node.KnowledgeBaseID] {
			continue
		}
		if len(allowedDocs) > 0 {
			if _, ok := allowedDocs[node.KnowledgeID]; !ok {
				continue
			}
		}
		byID[node.ID] = node
		if node.KnowledgeID != "" {
			if _, ok := seenDocs[node.KnowledgeID]; !ok {
				seenDocs[node.KnowledgeID] = struct{}{}
				docIDs = append(docIDs, node.KnowledgeID)
			}
		}
		text := strings.TrimSpace(node.CardSummary)
		if text == "" {
			text = node.Title
		}
		text = truncateUTF8(text, graphRecallBlockMax)
		if text != "" {
			blocks = append(blocks, types.GraphRecallBlock{
				Kind:   "node_card",
				NodeID: node.ID,
				Text:   text,
			})
		}
	}
	if len(docIDs) == 0 {
		return &types.GraphRecallPlan{Degraded: "no_bound_nodes"}, nil
	}

	relationLines := make([]string, 0, 10)
	seenRel := make(map[string]struct{})
	for _, edge := range append(edges, incoming...) {
		if edge == nil {
			continue
		}
		from, to := byID[edge.FromNodeID], byID[edge.ToNodeID]
		if from == nil || to == nil {
			continue
		}
		line := fmt.Sprintf("%s —%s→ %s", from.Title, edge.EdgeType, to.Title)
		if _, ok := seenRel[line]; ok {
			continue
		}
		seenRel[line] = struct{}{}
		relationLines = append(relationLines, line)
		if len(relationLines) >= 10 {
			break
		}
	}
	if len(relationLines) > 0 {
		blocks = append(blocks, types.GraphRecallBlock{
			Kind: "relations",
			Text: strings.Join(relationLines, "\n"),
		})
	}
	sort.SliceStable(docIDs, func(i, j int) bool { return docIDs[i] < docIDs[j] })
	planKBs := make([]string, 0, len(enabled))
	for id := range enabled {
		planKBs = append(planKBs, id)
	}
	sort.Strings(planKBs)
	return &types.GraphRecallPlan{
		DocumentIDs:      docIDs,
		DocumentKinds:    []string{"content"},
		ContextBlocks:    blocks,
		KnowledgeBaseIDs: planKBs,
	}, nil
}
