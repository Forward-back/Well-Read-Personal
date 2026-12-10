package types

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// Graph node types. Code files, whole documents and document sections share
// one node model so retrieval can coarse-recall cards uniformly.
const (
	NodeTypeCodeFile   = "code_file"
	NodeTypeDoc        = "doc"
	NodeTypeDocSection = "doc_section"
)

// Graph edge types persisted in the first version.
const (
	EdgeTypeContains   = "contains"
	EdgeTypeImports    = "imports"
	EdgeTypeReferences = "references"
)

// Card sync states mirror the RAG push lifecycle for a node card document.
const (
	CardSyncStatusNone    = "none"
	CardSyncStatusPending = "pending"
	CardSyncStatusSynced  = "synced"
	CardSyncStatusFailed  = "failed"
)

// Card summary sources.
const (
	CardSummarySourceHeuristic = "heuristic"
	CardSummarySourceLLM       = "llm"
)

// NodeIDMaxLength matches RAG documents.source_doc_id VARCHAR(64). Every node
// ID and `<nodeID>#card` card document ID must stay within this bound.
const NodeIDMaxLength = 64

// KnowledgeNode is one graph node: a code file, a document container, or a
// document section. Cards are indexes over content chunks, not content copies.
type KnowledgeNode struct {
	ID                string    `json:"id"                  gorm:"type:varchar(64);primaryKey"`
	TenantID          uint64    `json:"tenant_id"           gorm:"not null;index"`
	KnowledgeBaseID   string    `json:"knowledge_base_id"   gorm:"type:varchar(36);not null"`
	KnowledgeID       string    `json:"knowledge_id"        gorm:"type:varchar(36);index"`
	NodeType          string    `json:"node_type"           gorm:"type:varchar(20);not null"`
	ParentID          string    `json:"parent_id"           gorm:"type:varchar(64)"`
	Path              string    `json:"path"                gorm:"type:varchar(1024);not null;default:''"`
	Title             string    `json:"title"               gorm:"type:varchar(512);not null;default:''"`
	ContentHash       string    `json:"content_hash"        gorm:"type:varchar(64);not null;default:''"`
	SizeBytes         int64     `json:"size_bytes"          gorm:"not null;default:0"`
	LineCount         int       `json:"line_count"          gorm:"not null;default:0"`
	Metadata          JSON      `json:"metadata"            gorm:"type:json"`
	CardSummary       string    `json:"card_summary"        gorm:"type:text;not null;default:''"`
	CardSummarySource string    `json:"card_summary_source" gorm:"type:varchar(16);not null;default:'heuristic'"`
	CardModel         string    `json:"card_model"          gorm:"type:varchar(255);not null;default:''"`
	CardPromptVersion string    `json:"card_prompt_version" gorm:"type:varchar(32);not null;default:''"`
	CardHash          string    `json:"card_hash"           gorm:"type:varchar(64);not null;default:''"`
	CardSyncStatus    string    `json:"card_sync_status"    gorm:"type:varchar(16);not null;default:'none'"`
	CardSyncError     string    `json:"card_sync_error"     gorm:"type:text;not null;default:''"`
	GraphVersion      int64     `json:"graph_version"       gorm:"not null;default:0"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// TableName returns the graph node table name.
func (KnowledgeNode) TableName() string { return "knowledge_nodes" }

// BeforeCreate applies defaults for nullable text fields.
func (n *KnowledgeNode) BeforeCreate(_ *gorm.DB) error {
	if n.CardSummarySource == "" {
		n.CardSummarySource = CardSummarySourceHeuristic
	}
	if n.CardSyncStatus == "" {
		n.CardSyncStatus = CardSyncStatusNone
	}
	if len(n.Metadata) == 0 {
		n.Metadata = JSON("{}")
	}
	return nil
}

// CardDocumentID is the RAG document ID of a node card.
func CardDocumentID(nodeID string) string { return nodeID + "#card" }

// CardNodeID recovers the node ID from a card document ID.
func CardNodeID(documentID string) (string, bool) {
	if !strings.HasSuffix(documentID, "#card") {
		return "", false
	}
	return strings.TrimSuffix(documentID, "#card"), true
}

// KnowledgeEdge is a directed structural relation between two nodes.
type KnowledgeEdge struct {
	ID              string    `json:"id"                gorm:"type:varchar(36);primaryKey"`
	TenantID        uint64    `json:"tenant_id"         gorm:"not null;index"`
	KnowledgeBaseID string    `json:"knowledge_base_id" gorm:"type:varchar(36);not null"`
	FromNodeID      string    `json:"from_node_id"      gorm:"type:varchar(64);not null"`
	ToNodeID        string    `json:"to_node_id"        gorm:"type:varchar(64);not null"`
	EdgeType        string    `json:"edge_type"         gorm:"type:varchar(20);not null"`
	Weight          float64   `json:"weight"            gorm:"not null;default:1"`
	RawSpecifier    string    `json:"raw_specifier"     gorm:"type:text;not null;default:''"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// TableName returns the graph edge table name.
func (KnowledgeEdge) TableName() string { return "knowledge_edges" }

// UnresolvedImport records an import specifier the parser could not resolve.
type UnresolvedImport struct {
	Specifier string `json:"specifier"`
	Reason    string `json:"reason"`
}

// GraphRecallScope bounds graph-assisted retrieval to the caller's KB/doc
// whitelist. Empty document IDs means the whole KB.
type GraphRecallScope struct {
	TenantID         uint64
	KnowledgeBaseIDs []string
	DocumentIDs      []string
}

// GraphRecallBlock is a compact node card or relation note for the model. It
// is context, never citable evidence.
type GraphRecallBlock struct {
	Kind   string `json:"kind"`
	NodeID string `json:"node_id,omitempty"`
	Text   string `json:"text"`
}

// GraphRecallPlan is the shared two-stage recall result consumed by session QA
// and the Agent knowledge_search tool.
type GraphRecallPlan struct {
	DocumentIDs      []string
	NodeIDs          []string
	DocumentKinds    []string
	ContextBlocks    []GraphRecallBlock
	KnowledgeBaseIDs []string
	Degraded         string
}

// CoversKnowledgeBases reports whether the plan was built from exactly the
// requested KB set. Narrowing retrieval to plan.DocumentIDs while searching a
// wider KB set would silently drop every KB the plan did not cover.
func (p *GraphRecallPlan) CoversKnowledgeBases(ids []string) bool {
	if p == nil {
		return false
	}
	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) != "" {
			wanted[id] = struct{}{}
		}
	}
	if len(wanted) != len(p.KnowledgeBaseIDs) {
		return false
	}
	for _, id := range p.KnowledgeBaseIDs {
		if _, ok := wanted[id]; !ok {
			return false
		}
	}
	return true
}
