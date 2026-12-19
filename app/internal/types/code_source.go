package types

import "time"

// CodeSourceKind identifies where a code project comes from.
type CodeSourceKind string

const (
	CodeSourceLocal CodeSourceKind = "local"
	CodeSourceGit   CodeSourceKind = "git"
)

// CodeSourceRequest asks the app to scan a local directory or clone a Git
// repository and index its text/code files into one knowledge base.
type CodeSourceRequest struct {
	Kind     CodeSourceKind `json:"kind" binding:"required"`
	Path     string         `json:"path"`
	URL      string         `json:"url"`
	Branch   string         `json:"branch"`
	Ignore   []string       `json:"ignore"`
	MaxFiles int            `json:"max_files"`
}

// CodeSourceSyncResult reports one sync pass. FailedFiles, Warnings, GraphError,
// CardFailed and DurationMs are only populated by the async worker.
type CodeSourceSyncResult struct {
	SourceRoot  string   `json:"source_root"`
	Commit      string   `json:"commit,omitempty"`
	Files       int      `json:"files"`
	Chunks      int      `json:"chunks"`
	Skipped     int      `json:"skipped"`
	Deleted     int      `json:"deleted"`
	FailedFiles []string `json:"failed_files,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
	GraphError  string   `json:"graph_error,omitempty"`
	CardFailed  int      `json:"card_failed,omitempty"`
	DurationMs  int64    `json:"duration_ms,omitempty"`
}

// CodeSource sync task statuses and stages.
const (
	CodeSourceTaskPending   = "pending"
	CodeSourceTaskRunning   = "running"
	CodeSourceTaskSucceeded = "succeeded"
	CodeSourceTaskFailed    = "failed"

	CodeSourceStageScanning = "scanning"
	CodeSourceStageSaving   = "saving"
	CodeSourceStagePushing  = "pushing"
	CodeSourceStageGraphing = "graphing"
	CodeSourceStageCards    = "cards"
)

// CodeSourceSyncTask is one async code-source sync run. The partial unique
// index on (knowledge_base_id, source_key) WHERE status IN ('pending','running')
// keeps at most one active task per source; state lives in the database so
// Lite deployments without Redis expose the same progress.
type CodeSourceSyncTask struct {
	ID              string     `json:"id" gorm:"primaryKey;type:varchar(36)"`
	TenantID        uint64     `json:"tenant_id" gorm:"not null;index"`
	KnowledgeBaseID string     `json:"knowledge_base_id" gorm:"type:varchar(36);not null"`
	SourceKey       string     `json:"source_key" gorm:"type:varchar(64);not null"`
	Status          string     `json:"status" gorm:"type:varchar(16);not null;default:'pending'"`
	Stage           string     `json:"stage" gorm:"type:varchar(16);not null;default:''"`
	FilesDone       int        `json:"files_done" gorm:"not null;default:0"`
	FilesTotal      int        `json:"files_total" gorm:"not null;default:0"`
	Result          string     `json:"-" gorm:"type:text;not null;default:''"`
	Error           string     `json:"error" gorm:"type:text;not null;default:''"`
	Attempt         int        `json:"attempt" gorm:"not null;default:0"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
	HeartbeatAt     *time.Time `json:"heartbeat_at,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// CodeSourceSyncTaskView is the API shape for one task row plus its decoded
// result payload.
type CodeSourceSyncTaskView struct {
	ID              string                `json:"id"`
	TaskID          string                `json:"task_id"`
	KnowledgeBaseID string                `json:"knowledge_base_id"`
	SourceKey       string                `json:"source_key"`
	Status          string                `json:"status"`
	Stage           string                `json:"stage"`
	FilesDone       int                   `json:"files_done"`
	FilesTotal      int                   `json:"files_total"`
	Result          *CodeSourceSyncResult `json:"result,omitempty"`
	Error           string                `json:"error,omitempty"`
	Attempt         int                   `json:"attempt"`
	CreatedAt       time.Time             `json:"created_at"`
	StartedAt       *time.Time            `json:"started_at,omitempty"`
	FinishedAt      *time.Time            `json:"finished_at,omitempty"`
	HeartbeatAt     *time.Time            `json:"heartbeat_at,omitempty"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

// CodeSourceSyncPayload is the task payload consumed by the code-source sync
// worker.
type CodeSourceSyncPayload struct {
	TracingContext
	TenantID        uint64            `json:"tenant_id"`
	KnowledgeBaseID string            `json:"knowledge_base_id"`
	TaskID          string            `json:"task_id"`
	Request         CodeSourceRequest `json:"request"`
	Initiator       TaskInitiator     `json:"initiator,omitempty"`
}
