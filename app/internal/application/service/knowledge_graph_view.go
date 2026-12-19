package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// ErrKnowledgeGraphNodeNotFound is returned when the local graph's center
// node does not exist inside the requested knowledge base (or its knowledge
// row is soft-deleted).
var ErrKnowledgeGraphNodeNotFound = errors.New("graph node not found")

type knowledgeGraphViewService struct {
	repo interfaces.KnowledgeGraphRepository
}

// NewKnowledgeGraphViewService creates the read-only relationship graph view service.
func NewKnowledgeGraphViewService(repo interfaces.KnowledgeGraphRepository) interfaces.KnowledgeGraphViewService {
	return &knowledgeGraphViewService{repo: repo}
}

func pathKindFor(nodeType string) string {
	switch nodeType {
	case types.NodeTypeCodeFile:
		return types.GraphPathKindFile
	case types.NodeTypeDoc:
		return types.GraphPathKindFolder
	case types.NodeTypeDocSection:
		return types.GraphPathKindHeading
	default:
		return ""
	}
}

// nodeTypeRank orders node types in global truncation ties: doc > code_file > doc_section.
func nodeTypeRank(nodeType string) int {
	switch nodeType {
	case types.NodeTypeDoc:
		return 0
	case types.NodeTypeCodeFile:
		return 1
	case types.NodeTypeDocSection:
		return 2
	default:
		return 3
	}
}

// edgeTypePriority orders local-graph neighbor tie-breaks: contains > imports > references.
func edgeTypePriority(edgeType string) int {
	switch edgeType {
	case types.EdgeTypeContains:
		return 0
	case types.EdgeTypeImports:
		return 1
	case types.EdgeTypeReferences:
		return 2
	default:
		return 3
	}
}

func edgeOutranks(candidate, current *types.KnowledgeEdge) bool {
	if candidate.Weight != current.Weight {
		return candidate.Weight > current.Weight
	}
	cp, curp := edgeTypePriority(candidate.EdgeType), edgeTypePriority(current.EdgeType)
	if cp != curp {
		return cp < curp
	}
	return candidate.ID < current.ID
}

func computeGraphDegrees(
	nodeIDs map[string]*types.KnowledgeGraphNodeRow, edges []*types.KnowledgeEdge,
) ([]*types.KnowledgeEdge, map[string]int, map[string]int) {
	inDeg := make(map[string]int, len(nodeIDs))
	outDeg := make(map[string]int, len(nodeIDs))
	valid := make([]*types.KnowledgeEdge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if _, ok := nodeIDs[edge.FromNodeID]; !ok {
			continue
		}
		if _, ok := nodeIDs[edge.ToNodeID]; !ok {
			continue
		}
		valid = append(valid, edge)
		outDeg[edge.FromNodeID]++
		inDeg[edge.ToNodeID]++
	}
	return valid, inDeg, outDeg
}

func graphNodeView(row *types.KnowledgeGraphNodeRow, inDeg, outDeg map[string]int) types.KnowledgeGraphNodeView {
	in, out := inDeg[row.ID], outDeg[row.ID]
	return types.KnowledgeGraphNodeView{
		ID:          row.ID,
		NodeType:    row.NodeType,
		ParentID:    row.ParentID,
		Title:       row.Title,
		Path:        row.Path,
		PathKind:    pathKindFor(row.NodeType),
		FileName:    row.FileName,
		KnowledgeID: row.KnowledgeID,
		FolderID:    row.FolderID,
		FolderPath:  row.FolderPath,
		SizeBytes:   row.SizeBytes,
		LineCount:   row.LineCount,
		Degree:      in + out,
		InDegree:    in,
		OutDegree:   out,
	}
}

func graphEdgeView(edge *types.KnowledgeEdge) types.KnowledgeGraphEdgeView {
	return types.KnowledgeGraphEdgeView{
		FromNodeID: edge.FromNodeID,
		ToNodeID:   edge.ToNodeID,
		EdgeType:   edge.EdgeType,
		Weight:     edge.Weight,
	}
}

// trimGraphMetadata keeps scalar metadata fields only; array fields such as
// symbols/imports/imported_by stay out of the side-panel payload.
func trimGraphMetadata(raw types.JSON) map[string]interface{} {
	out := map[string]interface{}{}
	if len(raw) == 0 {
		return out
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return out
	}
	for key, value := range parsed {
		switch v := value.(type) {
		case string:
			out[key] = truncateUTF8(v, 256)
		case bool, float64:
			out[key] = v
		}
	}
	return out
}

func graphNodeDetailView(row *types.KnowledgeGraphNodeRow, inDeg, outDeg map[string]int) types.KnowledgeGraphNodeDetail {
	return types.KnowledgeGraphNodeDetail{
		KnowledgeGraphNodeView: graphNodeView(row, inDeg, outDeg),
		CardSummary:            row.CardSummary,
		CardSummarySource:      row.CardSummarySource,
		Metadata:               trimGraphMetadata(row.Metadata),
	}
}

func (s *knowledgeGraphViewService) GetGlobalGraph(
	ctx context.Context, kb *types.KnowledgeBase, query types.KnowledgeGraphQuery,
) (*types.KnowledgeGraphView, error) {
	view := &types.KnowledgeGraphView{
		KnowledgeBaseID: kb.ID,
		GraphEnabled:    kb.GraphEnabled,
		Nodes:           []types.KnowledgeGraphNodeView{},
		Edges:           []types.KnowledgeGraphEdgeView{},
	}
	if !kb.GraphEnabled {
		return view, nil
	}
	rows, err := s.repo.ListGraphNodes(ctx, kb.TenantID, kb.ID, query.NodeTypes, query.FolderPath)
	if err != nil {
		return nil, err
	}
	edges, err := s.repo.ListEdgesByKnowledgeBase(ctx, kb.TenantID, kb.ID)
	if err != nil {
		return nil, err
	}
	pending, failed, err := s.repo.CountKnowledgeParseStatuses(ctx, kb.TenantID, kb.ID)
	if err != nil {
		return nil, err
	}
	view.PendingKnowledgeCount = int(pending)
	view.FailedKnowledgeCount = int(failed)

	nodes := make(map[string]*types.KnowledgeGraphNodeRow, len(rows))
	for _, row := range rows {
		if row != nil {
			nodes[row.ID] = row
		}
	}
	validEdges, inDeg, outDeg := computeGraphDegrees(nodes, edges)
	view.TotalNodeCount = len(nodes)
	view.TotalEdgeCount = len(validEdges)

	selected, truncated := selectGlobalGraphNodes(nodes, inDeg, outDeg, types.KnowledgeGraphGlobalNodeLimit)
	view.Truncated = truncated
	ids := make([]string, 0, len(selected))
	for id := range selected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		view.Nodes = append(view.Nodes, graphNodeView(nodes[id], inDeg, outDeg))
	}
	for _, edge := range validEdges {
		if selected[edge.FromNodeID] && selected[edge.ToNodeID] {
			view.Edges = append(view.Edges, graphEdgeView(edge))
		}
	}
	view.ReturnedNodeCount = len(view.Nodes)
	return view, nil
}

// selectGlobalGraphNodes picks the top-N nodes by degree, adds every selected
// node's ancestor chain, then trims lowest-ranked nodes (with their
// descendants) until the limit holds again.
func selectGlobalGraphNodes(
	nodes map[string]*types.KnowledgeGraphNodeRow, inDeg, outDeg map[string]int, limit int,
) (map[string]bool, bool) {
	if len(nodes) <= limit {
		selected := make(map[string]bool, len(nodes))
		for id := range nodes {
			selected[id] = true
		}
		return selected, false
	}
	ranked := make([]*types.KnowledgeGraphNodeRow, 0, len(nodes))
	for _, row := range nodes {
		ranked = append(ranked, row)
	}
	degree := func(id string) int { return inDeg[id] + outDeg[id] }
	sort.SliceStable(ranked, func(i, j int) bool {
		di, dj := degree(ranked[i].ID), degree(ranked[j].ID)
		if di != dj {
			return di > dj
		}
		ri, rj := nodeTypeRank(ranked[i].NodeType), nodeTypeRank(ranked[j].NodeType)
		if ri != rj {
			return ri < rj
		}
		if ranked[i].Title != ranked[j].Title {
			return ranked[i].Title < ranked[j].Title
		}
		return ranked[i].ID < ranked[j].ID
	})
	selected := make(map[string]bool, limit)
	initial := make([]string, 0, limit)
	for i := 0; i < limit && i < len(ranked); i++ {
		selected[ranked[i].ID] = true
		initial = append(initial, ranked[i].ID)
	}
	for _, id := range initial {
		chainSeen := map[string]bool{id: true}
		current := nodes[id]
		for current != nil && current.ParentID != "" {
			parent, ok := nodes[current.ParentID]
			if !ok || chainSeen[parent.ID] {
				break
			}
			chainSeen[parent.ID] = true
			selected[parent.ID] = true
			current = parent
		}
	}
	if len(selected) > limit {
		children := make(map[string][]string)
		for _, row := range nodes {
			if row.ParentID == "" {
				continue
			}
			if _, ok := nodes[row.ParentID]; ok {
				children[row.ParentID] = append(children[row.ParentID], row.ID)
			}
		}
		for i := len(ranked) - 1; i >= 0 && len(selected) > limit; i-- {
			victim := ranked[i].ID
			if !selected[victim] {
				continue
			}
			queue := []string{victim}
			for len(queue) > 0 {
				current := queue[0]
				queue = queue[1:]
				if !selected[current] {
					continue
				}
				delete(selected, current)
				queue = append(queue, children[current]...)
			}
		}
	}
	return selected, true
}

func (s *knowledgeGraphViewService) GetLocalGraph(
	ctx context.Context, kb *types.KnowledgeBase, nodeID string, depth int,
) (*types.KnowledgeGraphLocalView, error) {
	if depth < types.KnowledgeGraphLocalMinDepth {
		depth = types.KnowledgeGraphLocalMinDepth
	}
	if depth > types.KnowledgeGraphLocalMaxDepth {
		depth = types.KnowledgeGraphLocalMaxDepth
	}
	view := &types.KnowledgeGraphLocalView{
		KnowledgeGraphView: types.KnowledgeGraphView{
			KnowledgeBaseID: kb.ID,
			GraphEnabled:    kb.GraphEnabled,
			Nodes:           []types.KnowledgeGraphNodeView{},
			Edges:           []types.KnowledgeGraphEdgeView{},
		},
		CenterNodeID: nodeID,
	}
	if !kb.GraphEnabled {
		return view, nil
	}
	centerRow, err := s.repo.GetGraphNodeDetail(ctx, kb.TenantID, kb.ID, nodeID)
	if err != nil {
		return nil, err
	}
	if centerRow == nil {
		return nil, ErrKnowledgeGraphNodeNotFound
	}
	rows, err := s.repo.ListGraphNodes(ctx, kb.TenantID, kb.ID, nil, "")
	if err != nil {
		return nil, err
	}
	edges, err := s.repo.ListEdgesByKnowledgeBase(ctx, kb.TenantID, kb.ID)
	if err != nil {
		return nil, err
	}
	pending, failed, err := s.repo.CountKnowledgeParseStatuses(ctx, kb.TenantID, kb.ID)
	if err != nil {
		return nil, err
	}
	view.PendingKnowledgeCount = int(pending)
	view.FailedKnowledgeCount = int(failed)

	nodes := make(map[string]*types.KnowledgeGraphNodeRow, len(rows))
	for _, row := range rows {
		if row != nil {
			nodes[row.ID] = row
		}
	}
	nodes[nodeID] = centerRow
	validEdges, inDeg, outDeg := computeGraphDegrees(nodes, edges)

	parents := make([]string, 0, 4)
	onChain := map[string]bool{nodeID: true}
	for current := centerRow; current != nil && current.ParentID != ""; {
		parent, ok := nodes[current.ParentID]
		if !ok || onChain[parent.ID] {
			break
		}
		onChain[parent.ID] = true
		parents = append(parents, parent.ID)
		current = parent
	}

	adjacency := make(map[string][]string, len(nodes))
	for _, edge := range validEdges {
		adjacency[edge.FromNodeID] = append(adjacency[edge.FromNodeID], edge.ToNodeID)
		adjacency[edge.ToNodeID] = append(adjacency[edge.ToNodeID], edge.FromNodeID)
	}
	distance := map[string]int{nodeID: 0}
	frontier := []string{nodeID}
	for hop := 1; hop <= depth && len(frontier) > 0; hop++ {
		next := make([]string, 0)
		layerSeen := make(map[string]bool)
		for _, current := range frontier {
			for _, other := range adjacency[current] {
				if _, ok := distance[other]; ok {
					continue
				}
				if layerSeen[other] {
					continue
				}
				layerSeen[other] = true
				distance[other] = hop
				next = append(next, other)
			}
		}
		frontier = next
	}

	bestEdge := make(map[string]*types.KnowledgeEdge)
	for _, edge := range validEdges {
		fromDist, fromOK := distance[edge.FromNodeID]
		toDist, toOK := distance[edge.ToNodeID]
		if !fromOK || !toOK {
			continue
		}
		if toDist < fromDist {
			if previous, ok := bestEdge[edge.FromNodeID]; !ok || edgeOutranks(edge, previous) {
				bestEdge[edge.FromNodeID] = edge
			}
		} else if fromDist < toDist {
			if previous, ok := bestEdge[edge.ToNodeID]; !ok || edgeOutranks(edge, previous) {
				bestEdge[edge.ToNodeID] = edge
			}
		}
	}

	neighbors := make([]string, 0, len(distance))
	for id, hop := range distance {
		if hop == 0 || onChain[id] {
			continue
		}
		neighbors = append(neighbors, id)
	}
	sort.SliceStable(neighbors, func(i, j int) bool {
		ni, nj := neighbors[i], neighbors[j]
		if distance[ni] != distance[nj] {
			return distance[ni] < distance[nj]
		}
		ei, ej := bestEdge[ni], bestEdge[nj]
		if (ei == nil) != (ej == nil) {
			return ei != nil
		}
		if ei != nil && ej != nil {
			if ei.Weight != ej.Weight {
				return ei.Weight > ej.Weight
			}
			pi, pj := edgeTypePriority(ei.EdgeType), edgeTypePriority(ej.EdgeType)
			if pi != pj {
				return pi < pj
			}
		}
		ti, tj := nodes[ni].Title, nodes[nj].Title
		if ti != tj {
			return ti < tj
		}
		return ni < nj
	})

	preTruncation := map[string]bool{nodeID: true}
	for _, id := range parents {
		preTruncation[id] = true
	}
	for _, id := range neighbors {
		preTruncation[id] = true
	}
	view.TotalNodeCount = len(preTruncation)
	for _, edge := range validEdges {
		if preTruncation[edge.FromNodeID] && preTruncation[edge.ToNodeID] {
			view.TotalEdgeCount++
		}
	}

	budget := types.KnowledgeGraphLocalNodeLimit - 1 - len(parents)
	if budget < 0 {
		budget = 0
	}
	keptNeighbors := neighbors
	if len(keptNeighbors) > budget {
		keptNeighbors = keptNeighbors[:budget]
		view.Truncated = true
	}
	finalSet := map[string]bool{nodeID: true}
	for _, id := range parents {
		finalSet[id] = true
	}
	for _, id := range keptNeighbors {
		finalSet[id] = true
	}

	finalIDs := make([]string, 0, len(finalSet))
	for id := range finalSet {
		finalIDs = append(finalIDs, id)
	}
	sort.Strings(finalIDs)
	for _, id := range finalIDs {
		if id == nodeID {
			center := graphNodeDetailView(centerRow, inDeg, outDeg)
			view.Center = &center
			view.Nodes = append(view.Nodes, center.KnowledgeGraphNodeView)
			continue
		}
		if row, ok := nodes[id]; ok {
			view.Nodes = append(view.Nodes, graphNodeView(row, inDeg, outDeg))
		}
	}
	for _, edge := range validEdges {
		if finalSet[edge.FromNodeID] && finalSet[edge.ToNodeID] {
			view.Edges = append(view.Edges, graphEdgeView(edge))
		}
	}
	view.ReturnedNodeCount = len(view.Nodes)
	return view, nil
}
