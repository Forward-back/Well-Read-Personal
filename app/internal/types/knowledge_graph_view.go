package types

// Read-only graph view limits. The global graph caps returned nodes and keeps
// each node's ancestor chain; the local graph reserves the center and its
// parent chain, then caps neighbors within the requested hop depth.
const (
	KnowledgeGraphGlobalNodeLimit = 5000
	KnowledgeGraphLocalNodeLimit  = 300
	KnowledgeGraphLocalMinDepth   = 1
	KnowledgeGraphLocalMaxDepth   = 2
)

// Path kinds describe the semantics of KnowledgeGraphNodeView.Path per node type.
const (
	GraphPathKindFile    = "file"
	GraphPathKindFolder  = "folder"
	GraphPathKindHeading = "heading"
)

// KnowledgeGraphQuery carries the optional global-graph filters.
type KnowledgeGraphQuery struct {
	NodeTypes  []string
	FolderPath string
}

// KnowledgeGraphNodeRow is the joined repo row backing a graph node view.
type KnowledgeGraphNodeRow struct {
	ID                string `gorm:"column:id"`
	NodeType          string `gorm:"column:node_type"`
	ParentID          string `gorm:"column:parent_id"`
	Title             string `gorm:"column:title"`
	Path              string `gorm:"column:path"`
	SizeBytes         int64  `gorm:"column:size_bytes"`
	LineCount         int    `gorm:"column:line_count"`
	KnowledgeID       string `gorm:"column:knowledge_id"`
	FileName          string `gorm:"column:file_name"`
	FolderID          string `gorm:"column:folder_id"`
	FolderPath        string `gorm:"column:folder_path"`
	CardSummary       string `gorm:"column:card_summary"`
	CardSummarySource string `gorm:"column:card_summary_source"`
	Metadata          JSON   `gorm:"column:metadata"`
}

// KnowledgeGraphNodeView is the slim node payload used by the global graph and
// by local-graph neighbors.
type KnowledgeGraphNodeView struct {
	ID          string `json:"id"`
	NodeType    string `json:"node_type"`
	ParentID    string `json:"parent_id"`
	Title       string `json:"title"`
	Path        string `json:"path"`
	PathKind    string `json:"path_kind"`
	FileName    string `json:"file_name"`
	KnowledgeID string `json:"knowledge_id"`
	FolderID    string `json:"folder_id"`
	FolderPath  string `json:"folder_path"`
	SizeBytes   int64  `json:"size_bytes"`
	LineCount   int    `json:"line_count"`
	Degree      int    `json:"degree"`
	InDegree    int    `json:"in_degree"`
	OutDegree   int    `json:"out_degree"`
}

// KnowledgeGraphNodeDetail adds card summary and trimmed metadata for the
// local-graph center node (also used by the side panel).
type KnowledgeGraphNodeDetail struct {
	KnowledgeGraphNodeView
	CardSummary       string                 `json:"card_summary"`
	CardSummarySource string                 `json:"card_summary_source"`
	Metadata          map[string]interface{} `json:"metadata"`
}

// KnowledgeGraphEdgeView is one edge between two visible nodes.
type KnowledgeGraphEdgeView struct {
	FromNodeID string  `json:"from_node_id"`
	ToNodeID   string  `json:"to_node_id"`
	EdgeType   string  `json:"edge_type"`
	Weight     float64 `json:"weight"`
}

// KnowledgeGraphView is the global-graph response.
type KnowledgeGraphView struct {
	KnowledgeBaseID       string                   `json:"knowledge_base_id"`
	GraphEnabled          bool                     `json:"graph_enabled"`
	TotalNodeCount        int                      `json:"total_node_count"`
	TotalEdgeCount        int                      `json:"total_edge_count"`
	ReturnedNodeCount     int                      `json:"returned_node_count"`
	Truncated             bool                     `json:"truncated"`
	PendingKnowledgeCount int                      `json:"pending_knowledge_count"`
	FailedKnowledgeCount  int                      `json:"failed_knowledge_count"`
	Nodes                 []KnowledgeGraphNodeView `json:"nodes"`
	Edges                 []KnowledgeGraphEdgeView `json:"edges"`
}

// KnowledgeGraphLocalView is the local-graph response: the global shape plus
// the center id and center detail.
type KnowledgeGraphLocalView struct {
	KnowledgeGraphView
	CenterNodeID string                    `json:"center_node_id"`
	Center       *KnowledgeGraphNodeDetail `json:"center"`
}
