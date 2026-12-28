package types

import (
	"encoding/json"
	"time"
)

// Agent risk levels for document operations.
const (
	AgentRiskL2 = "L2"
	AgentRiskL3 = "L3"
)

// Pending task statuses.
const (
	AgentPendingStatusPending  = "pending"
	AgentPendingStatusApplied  = "applied"
	AgentPendingStatusRejected = "rejected"
	AgentPendingStatusExpired  = "expired"
	AgentPendingStatusFailed   = "failed"
)

// Lineage relations.
const (
	DocLineageSplitFrom  = "split_from"
	DocLineageMergedFrom = "merged_from"
)

const (
	AgentPendingTTL       = 24 * time.Hour
	AgentConfirmTokenTTL  = 10 * time.Minute
	KnowledgeTrashKeepDays = 30
)

// AgentPendingTask is one dry-run preview awaiting owner confirmation.
type AgentPendingTask struct {
	ID                 string          `json:"id"                   gorm:"type:varchar(36);primaryKey"`
	TenantID           uint64          `json:"tenant_id"            gorm:"index"`
	UserID             string          `json:"user_id,omitempty"    gorm:"type:varchar(512)"`
	SessionID          string          `json:"session_id,omitempty" gorm:"type:varchar(36);index"`
	MessageID          string          `json:"message_id,omitempty" gorm:"type:varchar(36)"`
	ToolCallID         string          `json:"tool_call_id,omitempty" gorm:"type:varchar(36)"`
	ToolName           string          `json:"tool_name"            gorm:"type:varchar(64);not null"`
	RiskLevel          string          `json:"risk_level"           gorm:"type:varchar(8);not null"`
	Status             string          `json:"status"               gorm:"type:varchar(16);not null;default:'pending'"`
	TargetKnowledgeIDs JSON            `json:"target_knowledge_ids" gorm:"type:jsonb"`
	DryRun             JSON            `json:"dry_run"              gorm:"type:jsonb"`
	BaseVersionID      string          `json:"base_version_id,omitempty" gorm:"type:varchar(36)"`
	TokenHash          string          `json:"-"                    gorm:"type:varchar(64)"`
	TokenExpiresAt     *time.Time      `json:"token_expires_at,omitempty"`
	TokenConsumedAt    *time.Time      `json:"token_consumed_at,omitempty"`
	ConfirmComment     string          `json:"confirm_comment,omitempty"`
	AppliedVersionIDs  JSON            `json:"applied_version_ids"  gorm:"type:jsonb"`
	// ResolveDraftKnowledgeID marks a confirmed merge that should delete the
	// owner's draft for this document after the version is applied.
	ResolveDraftKnowledgeID string `json:"resolve_draft_knowledge_id,omitempty" gorm:"type:varchar(36);not null;default:''"`
	// PlanID/PlanStepIndexes bind this pending to an approved plan's steps.
	PlanID          string `json:"plan_id,omitempty"          gorm:"type:varchar(36);not null;default:''"`
	PlanStepIndexes JSON   `json:"plan_step_indexes,omitempty" gorm:"type:jsonb;not null;default:'[]'::jsonb"`
	Error           string `json:"error,omitempty"`
	ExpiresAt       time.Time `json:"expires_at"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Pending task views expose dry-run diffs without secrets.
type AgentPendingView struct {
	ID            string                     `json:"id"`
	SessionID     string                     `json:"session_id,omitempty"`
	MessageID     string                     `json:"message_id,omitempty"`
	ToolName      string                     `json:"tool_name"`
	RiskLevel     string                     `json:"risk_level"`
	Status        string                     `json:"status"`
	ExpiresAt     time.Time                  `json:"expires_at"`
	DryRun        map[string]interface{}     `json:"dry_run"`
	Error         string                     `json:"error,omitempty"`
	AppliedVersions []string                 `json:"applied_version_ids,omitempty"`
	PlanID          string                   `json:"plan_id,omitempty"`
	PlanStepIndexes []int                    `json:"plan_step_indexes,omitempty"`
	ResolveDraftKnowledgeID string           `json:"resolve_draft_knowledge_id,omitempty"`
}

// AgentConfirmRequest confirms or rejects a pending task.
type AgentConfirmRequest struct {
	Comment string `json:"comment"`
}

// AgentPendingExecuteResult reports the applied versions of a confirmed task.
type AgentPendingExecuteResult struct {
	PendingID      string   `json:"pending_id"`
	Status         string   `json:"status"`
	AppliedVersions []string `json:"applied_version_ids"`
	Message        string   `json:"message"`
}

// Session-scoped pending SSE event types.
const (
	AgentPendingEventSnapshot = "pending_snapshot"
	AgentPendingEventTerminal = "pending_terminal"
)

// AgentPendingEvent is one session pending SSE payload.
type AgentPendingEvent struct {
	Type      string              `json:"type"`
	SessionID string              `json:"session_id"`
	Pending   []*AgentPendingView `json:"pending,omitempty"`
	Task      *AgentPendingView   `json:"task,omitempty"`
}

// IsTerminalAgentPendingStatus reports whether status is one of the terminal
// pending task states pushed over the session event stream.
func IsTerminalAgentPendingStatus(status string) bool {
	switch status {
	case AgentPendingStatusApplied, AgentPendingStatusRejected, AgentPendingStatusExpired, AgentPendingStatusFailed:
		return true
	default:
		return false
	}
}

// DocLineage records split/merge provenance between documents.
type DocLineage struct {
	ID             string    `json:"id"              gorm:"type:varchar(36);primaryKey"`
	TenantID       uint64    `json:"tenant_id"       gorm:"index"`
	SrcKnowledgeID string    `json:"src_knowledge_id" gorm:"type:varchar(36)"`
	SrcVersionID   string    `json:"src_version_id,omitempty" gorm:"type:varchar(36)"`
	DstKnowledgeID string    `json:"dst_knowledge_id" gorm:"type:varchar(36);index"`
	DstVersionID   string    `json:"dst_version_id,omitempty" gorm:"type:varchar(36)"`
	Relation       string    `json:"relation"        gorm:"type:varchar(24)"`
	PendingTaskID  string    `json:"pending_task_id,omitempty" gorm:"type:varchar(36)"`
	CreatedAt      time.Time `json:"created_at"`
}

// TableName pins lineage rows to the singular table created by migration 12.
func (DocLineage) TableName() string { return "doc_lineage" }

// Trash views.
type KnowledgeTrashItem struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	FileName      string    `json:"file_name"`
	KnowledgeBaseID string  `json:"knowledge_base_id"`
	FileType      string    `json:"file_type"`
	DeletedAt     time.Time `json:"deleted_at"`
	PurgeAfter    time.Time `json:"purge_after"`
	Size          int64     `json:"size"`
}

type KnowledgeTrashList struct {
	Total int64               `json:"total"`
	Items []KnowledgeTrashItem `json:"items"`
}

// ---- tool argument payloads ----------------------------------------------

type SplitDocumentArgs struct {
	KnowledgeID       string `json:"knowledge_id"`
	Heading           string `json:"heading"`
	HeadingLevel      int    `json:"heading_level"`
	NewTitle          string `json:"new_title"`
	ExpectedVersionID string `json:"expected_version_id"`
	ToolSummary       string `json:"tool_summary"`
}

type MergeDocumentsArgs struct {
	KnowledgeIDs      []string `json:"knowledge_ids"`
	Title             string   `json:"title"`
	ExpectedVersionID string   `json:"expected_version_id"`
	ToolSummary       string   `json:"tool_summary"`
}

type DeleteDocumentsArgs struct {
	KnowledgeIDs []string `json:"knowledge_ids"`
	ToolSummary  string   `json:"tool_summary"`
}

type RestoreDocumentsArgs struct {
	KnowledgeIDs []string `json:"knowledge_ids"`
	ToolSummary  string   `json:"tool_summary"`
}

type OverwriteDocumentArgs struct {
	KnowledgeID       string `json:"knowledge_id"`
	Content           string `json:"content"`
	ExpectedVersionID string `json:"expected_version_id"`
	ToolSummary       string `json:"tool_summary"`
}

type RevertDocumentArgs struct {
	KnowledgeID       string `json:"knowledge_id"`
	TargetVersionID   string `json:"target_version_id"`
	ToolSummary       string `json:"tool_summary"`
}

// ---- plan payloads stored in dry_run -------------------------------------

// DiffLine is one row of a line-level diff attached to a pending plan.
type DiffLine struct {
	Type string `json:"type"` // same | add | del | skip
	Text string `json:"text"`
}

type SplitPlan struct {
	SourceID          string `json:"source_id"`
	SourceTitle       string `json:"source_title"`
	Heading           string `json:"heading"`
	NewTitle          string `json:"new_title"`
	RemainingTitle    string `json:"remaining_title"`
	NewMarkdown       string `json:"new_markdown"`
	RemainingMarkdown string `json:"remaining_markdown"`
	BaseVersionID     string `json:"base_version_id"`
	BaseVersionLabel  string `json:"base_version_label"`
}

type MergePlan struct {
	TargetTitle    string   `json:"target_title"`
	SourceIDs      []string `json:"source_ids"`
	SourceTitles   []string `json:"source_titles"`
	MergedMarkdown string   `json:"merged_markdown"`
	BaseVersions   []string `json:"base_version_ids"`
}

type DeletePlan struct {
	Documents []TrashPlanDocument `json:"documents"`
}

type RestorePlan struct {
	Documents []TrashPlanDocument `json:"documents"`
}

type TrashPlanDocument struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type OverwritePlan struct {
	KnowledgeID      string `json:"knowledge_id"`
	Title            string `json:"title"`
	NewMarkdown      string `json:"new_markdown"`
	DiffLines        []DiffLine `json:"-"`
	BaseVersionID    string `json:"base_version_id"`
	BaseVersionLabel string `json:"base_version_label"`
	AddedLines       int    `json:"added_lines"`
	RemovedLines     int    `json:"removed_lines"`
}

type RevertPlan struct {
	KnowledgeID      string `json:"knowledge_id"`
	Title            string `json:"title"`
	TargetVersionID  string `json:"target_version_id"`
	TargetVersionLabel string `json:"target_version_label"`
	TargetMarkdown   string `json:"target_markdown"`
	DiffLines        []DiffLine `json:"-"`
}

// EditSectionEdit records one aggregated section edit in an approve-mode plan.
type EditSectionEdit struct {
	Heading      string `json:"heading"`
	HeadingLevel int    `json:"heading_level,omitempty"`
	Occurrence   int    `json:"occurrence,omitempty"`
	Action       string `json:"action"`
	Summary      string `json:"summary,omitempty"`
}

// EditDocumentPlan is the approve-mode dry-run for edit_document_section.
type EditDocumentPlan struct {
	KnowledgeID      string            `json:"knowledge_id"`
	Title            string            `json:"title"`
	NewMarkdown      string            `json:"new_markdown"`
	BaseVersionID    string            `json:"base_version_id"`
	BaseVersionLabel string            `json:"base_version_label"`
	DiffLines        []DiffLine        `json:"-"`
	AddedLines       int               `json:"added_lines"`
	RemovedLines     int               `json:"removed_lines"`
	Edits            []EditSectionEdit `json:"edits"`
}

// CreateDocumentPlan is the approve-mode dry-run for create_document.
type CreateDocumentPlan struct {
	KnowledgeBaseID string     `json:"knowledge_base_id"`
	FolderID        string     `json:"folder_id"`
	Title           string     `json:"title"`
	Markdown        string     `json:"markdown"`
	DiffLines       []DiffLine `json:"-"`
	AddedLines      int        `json:"added_lines"`
}

// AgentMarkdownCommitRequest replaces a document's full markdown and records
// an audited version (used by confirmed L2/L3 plans).
type AgentMarkdownCommitRequest struct {
	KnowledgeID       string
	ActorID           string
	SessionID         string
	MessageID         string
	ToolName          string
	PendingTaskID     string
	SourceType        string
	Title             string
	Description       string
	Markdown          string
	ExpectedVersionID string
}

// AgentPendingPlanRequest carries one tool's dry-run input.
type AgentPendingPlanRequest struct {
	ToolName  string
	RiskLevel string
	Scope     AgentWorkspaceScope
	Turn      AgentWorkspaceTurnContext
	Split     *SplitDocumentArgs
	Merge     *MergeDocumentsArgs
	Delete    *DeleteDocumentsArgs
	Restore   *RestoreDocumentsArgs
	Overwrite *OverwriteDocumentArgs
	Revert    *RevertDocumentArgs
	Edit      *EditDocumentSectionArgs
	Create    *CreateDocumentArgs
	// PendingID updates an existing aggregated L1 pending in the same turn.
	PendingID string
	// PlanStepIndex is set when the write executes an approved plan step.
	PlanStepIndex *int
}

// EncodePlan stores a plan into the DryRun JSON column. diffLines (optional)
// carries the structured line diff for the confirm card.
func EncodePlan(toolName string, plan interface{}, diff string, diffLines []DiffLine) JSON {
	payload := map[string]interface{}{
		"tool": toolName,
		"plan": plan,
		"diff": diff,
	}
	if len(diffLines) > 0 {
		payload["diff_lines"] = diffLines
	}
	raw, _ := json.Marshal(payload)
	return JSON(raw)
}
