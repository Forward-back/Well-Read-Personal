package types

import "time"

// AgentWorkspaceSurface marks sessions owned by the Agent workspace. Chat and
// reading session lists exclude it.
const AgentWorkspaceSurface = "agent"

// Agent workspace tool names (risk level in parentheses).
const (
	AgentToolUseSkill               = "use_skill"                // L0
	AgentToolListDocuments          = "list_documents"           // L0
	AgentToolListFolders            = "list_folders"             // L0
	AgentToolGetDocument            = "get_document"             // L0
	AgentToolSearchDocuments        = "search_documents"         // L0
	AgentToolExtractKnowledgePoints = "extract_knowledge_points" // L0
	AgentToolEditDocumentSection    = "edit_document_section"    // L1
	AgentToolCreateDocument         = "create_document"          // L1
	AgentToolSplitDocument          = "split_document"           // L2 (dry-run)
	AgentToolMergeDocuments         = "merge_documents"          // L2 (dry-run)
	AgentToolRevertDocument         = "revert_document"          // L2 (dry-run)
	AgentToolDeleteDocument         = "delete_document"          // L3 (dry-run)
	AgentToolRestoreDocument        = "restore_document"         // L3 (dry-run)
	AgentToolOverwriteDocument      = "overwrite_document"       // L3 (dry-run)
	AgentToolSubmitPlan             = "submit_plan"              // L0 (plan mode)
	AgentToolUpdatePlanProgress     = "update_plan_progress"     // L0 (plan execution)
	AgentToolWebSearch              = "web_search"               // L0 (read-only, capped results)
)

// AgentIllegalInstructionRefusal is the fixed reply for privilege-escalation
// prompts; keep prompt text, tests and future UI copy in sync.
const AgentIllegalInstructionRefusal = "检测到非法指令，出于安全不予回应"

// AgentWorkspaceToolNames is the whitelist registered for workspace runs in
// approve/full modes. Plan mode registers only the read-only tools plus
// submit_plan; update_plan_progress appears only during plan execution.
var AgentWorkspaceToolNames = []string{
	AgentToolUseSkill,
	AgentToolListDocuments,
	AgentToolListFolders,
	AgentToolGetDocument,
	AgentToolSearchDocuments,
	AgentToolExtractKnowledgePoints,
	AgentToolWebSearch,
	AgentToolEditDocumentSection,
	AgentToolCreateDocument,
	AgentToolSplitDocument,
	AgentToolMergeDocuments,
	AgentToolRevertDocument,
	AgentToolDeleteDocument,
	AgentToolRestoreDocument,
	AgentToolOverwriteDocument,
	AgentToolUpdatePlanProgress,
}

// AgentWorkspaceReadOnlyToolNames are the tools available in plan mode.
var AgentWorkspaceReadOnlyToolNames = []string{
	AgentToolUseSkill,
	AgentToolListDocuments,
	AgentToolListFolders,
	AgentToolGetDocument,
	AgentToolSearchDocuments,
	AgentToolExtractKnowledgePoints,
	AgentToolWebSearch,
	AgentToolSubmitPlan,
}

// AgentWorkspaceScope is the authoritative KB/document scope of a session.
// Tool arguments never widen it.
type AgentWorkspaceScope struct {
	TenantID         uint64
	UserID           string
	WorkspaceID      string
	KnowledgeBaseIDs []string
	KnowledgeIDs     []string
}

// AgentWorkspaceTurnContext carries the audit trail of the current turn.
type AgentWorkspaceTurnContext struct {
	SessionID string
	MessageID string
	ActorID   string
	// Model call used by extract_knowledge_points.
	ChatModelID string
	// L1 edits committed so far this turn.
	EditCount int
	// WriteMode is snapshotted at turn start: plan, approve, or full.
	WriteMode string
	// PlanID/PlanStepIndexes bind writes made while executing an approved plan.
	PlanID          string
	PlanStepIndexes []int
	// ResolveDraftKnowledgeID marks a draft-merge turn; the draft is removed
	// only after a version of that document is applied.
	ResolveDraftKnowledgeID string
}

// AgentWorkspace groups Agent sessions and owns their knowledge-base scope.
// Sessions keep their own title/model/messages; document visibility is always
// derived from the workspace scope, never from per-session tool arguments.
type AgentWorkspace struct {
	ID               string      `json:"id"                gorm:"type:varchar(36);primaryKey"`
	TenantID         uint64      `json:"tenant_id"         gorm:"index"`
	UserID           string      `json:"user_id,omitempty" gorm:"type:varchar(512)"`
	Title            string      `json:"title"             gorm:"type:varchar(255);not null;default:''"`
	KnowledgeBaseIDs StringArray `json:"knowledge_base_ids" gorm:"type:jsonb;not null;default:'[]'"`
	KnowledgeIDs     StringArray `json:"knowledge_ids,omitempty" gorm:"type:jsonb;not null;default:'[]'"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

// TableName pins workspaces to the table created by migration 13.
func (AgentWorkspace) TableName() string { return "agent_workspaces" }

// AgentWorkspaceView is the workspace shape exposed to the workspace UI.
type AgentWorkspaceView struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	KnowledgeBaseIDs []string  `json:"knowledge_base_ids"`
	KnowledgeIDs     []string  `json:"knowledge_ids,omitempty"`
	SessionCount     int64     `json:"session_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// CreateAgentWorkspaceRequest creates a workspace with its KB scope.
type CreateAgentWorkspaceRequest struct {
	Title            string   `json:"title"`
	KnowledgeBaseIDs []string `json:"knowledge_base_ids"`
	KnowledgeIDs     []string `json:"knowledge_ids,omitempty"`
}

// UpdateAgentWorkspaceRequest patches workspace title/scope.
type UpdateAgentWorkspaceRequest struct {
	Title            *string  `json:"title,omitempty"`
	KnowledgeBaseIDs []string `json:"knowledge_base_ids,omitempty"`
	KnowledgeIDs     []string `json:"knowledge_ids,omitempty"`
}

// AgentWorkspaceSessionView is the session shape exposed to the workspace UI.
type AgentWorkspaceSessionView struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"workspace_id"`
	Title            string     `json:"title"`
	Surface          string     `json:"surface"`
	ModelID          string     `json:"model_id"`
	SkillID          string     `json:"skill_id"`
	SkillName        string     `json:"skill_name,omitempty"`
	WriteMode        string     `json:"write_mode,omitempty"`
	KnowledgeBaseIDs []string   `json:"knowledge_base_ids"`
	KnowledgeIDs     []string   `json:"knowledge_ids,omitempty"`
	IsPinned         bool       `json:"is_pinned"`
	PinnedAt         *time.Time `json:"pinned_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// CreateAgentWorkspaceSessionRequest opens a session inside a workspace. The
// KB fields are legacy fallbacks: new callers pass WorkspaceID and inherit the
// workspace scope.
type CreateAgentWorkspaceSessionRequest struct {
	WorkspaceID      string   `json:"workspace_id"`
	Title            string   `json:"title"`
	ModelID          string   `json:"model_id"`
	SkillID          string   `json:"skill_id,omitempty"`
	WriteMode        string   `json:"write_mode,omitempty"`
	KnowledgeBaseIDs []string `json:"knowledge_base_ids,omitempty"`
	KnowledgeIDs     []string `json:"knowledge_ids,omitempty"`
}

// UpdateAgentWorkspaceSessionRequest patches editable session fields. KB scope
// lives on the workspace; the legacy KB fields are ignored here. SkillID is a
// pointer so an explicit empty string clears the session skill.
type UpdateAgentWorkspaceSessionRequest struct {
	Title            *string  `json:"title,omitempty"`
	ModelID          *string  `json:"model_id,omitempty"`
	SkillID          *string  `json:"skill_id,omitempty"`
	WriteMode        *string  `json:"write_mode,omitempty"`
	IsPinned         *bool    `json:"is_pinned,omitempty"`
	KnowledgeBaseIDs []string `json:"knowledge_base_ids,omitempty"`
	KnowledgeIDs     []string `json:"knowledge_ids,omitempty"`
}

// AgentWorkspaceRunRequest is the SSE chat body. PlanID resumes execution of
// an approved plan instead of a normal chat turn.
type AgentWorkspaceRunRequest struct {
	Query            string `json:"query"`
	PlanID           string `json:"plan_id,omitempty"`
	DraftKnowledgeID string `json:"draft_knowledge_id,omitempty"`
}

// DocumentContentView is a document rendered as markdown, live or at a version.
type DocumentContentView struct {
	KnowledgeID      string      `json:"knowledge_id"`
	KnowledgeBaseID  string      `json:"knowledge_base_id"`
	Title            string      `json:"title"`
	FileName         string      `json:"file_name"`
	Markdown         string      `json:"markdown"`
	ChunkCount       int         `json:"chunk_count"`
	CharCount        int         `json:"char_count"`
	Truncated        bool        `json:"truncated"`
	EngineSyncStatus string      `json:"engine_sync_status"`
	Version          *DocVersion `json:"version,omitempty"`
}

// DocVersionAudit is the agent audit trail attached to a commit.
type DocVersionAudit struct {
	SessionID     *string
	MessageID     *string
	ToolName      *string
	PendingTaskID *string
}

// AgentDocumentEditRequest applies one heading-scoped section edit.
type AgentDocumentEditRequest struct {
	KnowledgeID       string
	SessionID         string
	MessageID         string
	ToolName          string
	ActorID           string
	Heading           string
	HeadingLevel      int
	Occurrence        int
	Action            string // replace | append | prepend | delete
	Content           string
	ExpectedVersionID string
	Summary           string
	PlanStepIndex     *int
}

// AgentDocumentEditResult reports a committed section edit.
type AgentDocumentEditResult struct {
	DocumentID           string `json:"document_id"`
	Title                string `json:"title"`
	SectionHeading       string `json:"section_heading"`
	Action               string `json:"action"`
	VersionID            string `json:"version_id"`
	VersionLabel         string `json:"version_label"`
	PreviousVersionID    string `json:"previous_version_id"`
	PreviousVersionLabel string `json:"previous_version_label"`
	ChangedLinesAdded    int    `json:"changed_lines_added"`
	ChangedLinesRemoved  int    `json:"changed_lines_removed"`
	EngineSyncStatus     string `json:"engine_sync_status"`
}

// AgentDocumentEditPreview is the dry-run of one section edit: the proposed
// full markdown plus the base version the preview was computed against.
type AgentDocumentEditPreview struct {
	DocumentID          string `json:"document_id"`
	Title               string `json:"title"`
	SectionHeading      string `json:"section_heading"`
	Action              string `json:"action"`
	BaseVersionID       string `json:"base_version_id"`
	BaseVersionLabel    string `json:"base_version_label"`
	NewMarkdown         string `json:"new_markdown"`
	ChangedLinesAdded   int    `json:"changed_lines_added"`
	ChangedLinesRemoved int    `json:"changed_lines_removed"`
}

// AgentDocumentCreateRequest creates a new markdown document.
type AgentDocumentCreateRequest struct {
	KnowledgeBaseID string
	FolderID        string
	Title           string
	Content         string
	SessionID       string
	MessageID       string
	ToolName        string
	ActorID         string
	PlanStepIndex   *int
}

// AgentDocumentCreateResult reports a created document and its baseline version.
type AgentDocumentCreateResult struct {
	DocumentID       string `json:"document_id"`
	Title            string `json:"title"`
	KnowledgeBaseID  string `json:"knowledge_base_id"`
	FolderID         string `json:"folder_id"`
	VersionID        string `json:"version_id"`
	VersionLabel     string `json:"version_label"`
	EngineSyncStatus string `json:"engine_sync_status"`
}

// ListDocumentsRequest filters list_documents.
type ListDocumentsRequest struct {
	KnowledgeBaseID string `json:"knowledge_base_id"`
	FolderID        string `json:"folder_id"`
	Keyword         string `json:"keyword"`
	Limit           int    `json:"limit"`
}

// ListFoldersRequest filters list_folders.
type ListFoldersRequest struct {
	KnowledgeBaseID string `json:"knowledge_base_id"`
}

// WorkspaceFolderSummary is one folder returned by list_folders. Only folders
// that currently hold in-scope documents are listed.
type WorkspaceFolderSummary struct {
	KnowledgeBaseID   string `json:"knowledge_base_id"`
	KnowledgeBaseName string `json:"knowledge_base_name"`
	FolderID          string `json:"folder_id"`
	Path              string `json:"path"`
	DocumentCount     int    `json:"document_count"`
}

// WorkspaceFolderList is the list_folders result.
type WorkspaceFolderList struct {
	Count   int                      `json:"count"`
	Folders []WorkspaceFolderSummary `json:"folders"`
}

// GetDocumentRequest selects get_document output size.
type GetDocumentRequest struct {
	KnowledgeID string `json:"knowledge_id"`
	MaxChars    int    `json:"max_chars"`
}

// SearchDocumentsRequest filters search_documents.
type SearchDocumentsRequest struct {
	Query            string   `json:"query"`
	KnowledgeBaseIDs []string `json:"knowledge_base_ids"`
	DocumentIDs      []string `json:"document_ids"`
	Limit            int      `json:"limit"`
}

// ExtractKnowledgePointsRequest filters extract_knowledge_points.
type ExtractKnowledgePointsRequest struct {
	KnowledgeID string `json:"knowledge_id"`
	Focus       string `json:"focus"`
	MaxPoints   int    `json:"max_points"`
}

// EditDocumentSectionArgs is the raw edit_document_section tool payload.
type EditDocumentSectionArgs struct {
	KnowledgeID       string `json:"knowledge_id"`
	Heading           string `json:"heading"`
	HeadingLevel      int    `json:"heading_level"`
	Occurrence        int    `json:"occurrence"`
	Action            string `json:"action"`
	Content           string `json:"content"`
	ExpectedVersionID string `json:"expected_version_id"`
	ToolSummary       string `json:"tool_summary"`
	PlanStepIndex     *int   `json:"plan_step_index,omitempty"`
}

// CreateDocumentArgs is the raw create_document tool payload.
type CreateDocumentArgs struct {
	KnowledgeBaseID string `json:"knowledge_base_id"`
	FolderID        string `json:"folder_id"`
	Title           string `json:"title"`
	Content         string `json:"content"`
	PlanStepIndex   *int   `json:"plan_step_index,omitempty"`
}

// WorkspaceDocumentSummary is one row of list_documents.
type WorkspaceDocumentSummary struct {
	ID              string `json:"document_id"`
	Title           string `json:"title"`
	FileName        string `json:"file_name"`
	KnowledgeBaseID string `json:"knowledge_base_id"`
	FolderID        string `json:"folder_id,omitempty"`
	ParseStatus     string `json:"parse_status"`
	SyncStatus      string `json:"engine_sync_status"`
}

// WorkspaceDocumentList is the list_documents result.
type WorkspaceDocumentList struct {
	Count     int                        `json:"count"`
	Documents []WorkspaceDocumentSummary `json:"documents"`
}

// DocVersionSummary is a compact version entry exposed to the agent.
type DocVersionSummary struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	SourceType string `json:"source_type"`
	CreatedAt  string `json:"created_at"`
}

// WorkspaceDocumentContentResult is the get_document result.
type WorkspaceDocumentContentResult struct {
	DocumentID       string              `json:"document_id"`
	Title            string              `json:"title"`
	VersionID        string              `json:"version_id,omitempty"`
	VersionLabel     string              `json:"version_label,omitempty"`
	EngineSyncStatus string              `json:"engine_sync_status"`
	ChunkCount       int                 `json:"chunk_count"`
	CharCount        int                 `json:"char_count"`
	Truncated        bool                `json:"truncated"`
	Markdown         string              `json:"markdown"`
	Versions         []DocVersionSummary `json:"versions,omitempty"`
}

// WorkspaceSearchHit is one search_documents result row.
type WorkspaceSearchHit struct {
	DocumentID    string  `json:"document_id"`
	DocumentTitle string  `json:"document_title"`
	ChunkIndex    int     `json:"chunk_index"`
	Score         float64 `json:"score"`
	Excerpt       string  `json:"excerpt"`
}

// WorkspaceSearchResult is the search_documents result.
type WorkspaceSearchResult struct {
	Count        int                  `json:"count"`
	SearchSource string               `json:"search_source"`
	Results      []WorkspaceSearchHit `json:"results"`
}

// WorkspaceKnowledgePoints is the extract_knowledge_points result.
type WorkspaceKnowledgePoints struct {
	DocumentID string   `json:"document_id"`
	Title      string   `json:"title"`
	Points     []string `json:"points"`
}

// UseSkillRequest selects a tenant skill by id or name. Both empty lists the
// enabled skills instead of loading one.
type UseSkillRequest struct {
	SkillID string `json:"skill_id,omitempty"`
	Name    string `json:"name,omitempty"`
}

// WorkspaceSkillSummary is one enabled skill row offered to the agent.
type WorkspaceSkillSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
}

// UseSkillResult is the use_skill result: either a skill list or one loaded
// skill with its instructions. Scripts are never executed by this tool.
type UseSkillResult struct {
	Mode         string                  `json:"mode"` // list | loaded
	Skills       []WorkspaceSkillSummary `json:"skills,omitempty"`
	Skill        *WorkspaceSkillSummary  `json:"skill,omitempty"`
	ContentHash  string                  `json:"content_hash,omitempty"`
	Instructions string                  `json:"instructions,omitempty"`
}
