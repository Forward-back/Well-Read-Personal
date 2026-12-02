package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// Agent plan statuses. A plan body lives in the .gaze home; the row below only
// indexes it and carries the execution state used by the UI.
const (
	AgentPlanStatusDraft     = "draft"
	AgentPlanStatusApproved  = "approved"
	AgentPlanStatusExecuting = "executing"
	AgentPlanStatusPaused    = "paused"
	AgentPlanStatusExecuted  = "executed"
	AgentPlanStatusFailed    = "failed"
	AgentPlanStatusRejected  = "rejected"
)

// Agent plan step statuses mirror the Markdown checkbox state.
const (
	AgentPlanStepPending    = "pending"
	AgentPlanStepInProgress = "in_progress"
	AgentPlanStepWaiting    = "waiting_confirm"
	AgentPlanStepDone       = "done"
	AgentPlanStepBlocked    = "blocked"
)

// AgentPlanStep is one parsed checkbox row of the plan document.
type AgentPlanStep struct {
	Index  int    `json:"index"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// AgentPlanDocuments records the document versions the plan was generated from.
type AgentPlanDocument struct {
	KnowledgeID string `json:"knowledge_id"`
	Title       string `json:"title"`
	VersionID   string `json:"version_id"`
}

// AgentPlanSteps is the JSON column list used by the plan index.
type AgentPlanSteps []AgentPlanStep

func (s AgentPlanSteps) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return string(raw), nil
}

func (s *AgentPlanSteps) Scan(value interface{}) error {
	if value == nil {
		*s = AgentPlanSteps{}
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("AgentPlanSteps.Scan: unsupported type %T", value)
	}
	if len(data) == 0 {
		*s = AgentPlanSteps{}
		return nil
	}
	return json.Unmarshal(data, s)
}

// AgentPlanDocumentList is the JSON column list used by the plan index.
type AgentPlanDocumentList []AgentPlanDocument

func (l AgentPlanDocumentList) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	raw, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	return string(raw), nil
}

func (l *AgentPlanDocumentList) Scan(value interface{}) error {
	if value == nil {
		*l = AgentPlanDocumentList{}
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("AgentPlanDocumentList.Scan: unsupported type %T", value)
	}
	if len(data) == 0 {
		*l = AgentPlanDocumentList{}
		return nil
	}
	return json.Unmarshal(data, l)
}

// AgentPlan is the database index for one plan document under .gaze/plans.
type AgentPlan struct {
	ID            string                `json:"id"             gorm:"type:varchar(36);primaryKey"`
	TenantID      uint64                `json:"tenant_id"      gorm:"index"`
	UserID        string                `json:"user_id"        gorm:"type:varchar(512)"`
	WorkspaceID   string                `json:"workspace_id"   gorm:"type:varchar(36)"`
	SessionID     string                `json:"session_id"     gorm:"type:varchar(36);index"`
	MessageID     string                `json:"message_id"     gorm:"type:varchar(36)"`
	Title         string                `json:"title"          gorm:"type:varchar(255);not null;default:''"`
	FilePath      string                `json:"file_path"      gorm:"type:varchar(512);not null;default:''"`
	Status        string                `json:"status"         gorm:"type:varchar(16);not null;default:'draft'"`
	StepState     AgentPlanSteps        `json:"steps"          gorm:"type:jsonb;not null"`
	BaseDocuments AgentPlanDocumentList `json:"base_documents" gorm:"type:jsonb;not null"`
	Revision      int                   `json:"revision"       gorm:"not null;default:1"`
	ExecutionMode string                `json:"execution_mode" gorm:"type:varchar(16);not null;default:''"`
	ApprovedAt    *time.Time            `json:"approved_at,omitempty"`
	ExecutedAt    *time.Time            `json:"executed_at,omitempty"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
}

// TableName pins plan indexes to the table created by migration 17.
func (AgentPlan) TableName() string { return "agent_plans" }

// AgentPlanView is the UI shape: index metadata plus the current plan body.
type AgentPlanView struct {
	ID            string                `json:"id"`
	SessionID     string                `json:"session_id"`
	MessageID     string                `json:"message_id,omitempty"`
	Title         string                `json:"title"`
	Status        string                `json:"status"`
	Steps         []AgentPlanStep       `json:"steps"`
	BaseDocuments AgentPlanDocumentList `json:"base_documents"`
	Revision      int                   `json:"revision"`
	ExecutionMode string                `json:"execution_mode,omitempty"`
	Content       string                `json:"content"`
	ReadOnly      bool                  `json:"read_only"`
	StaleDocuments []AgentPlanDocument  `json:"stale_documents,omitempty"`
	ApprovedAt    *time.Time            `json:"approved_at,omitempty"`
	ExecutedAt    *time.Time            `json:"executed_at,omitempty"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
}

// SubmitPlanRequest is the submit_plan tool payload.
type SubmitPlanRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

// UpdatePlanRequest saves a user edit of the plan body.
type UpdatePlanRequest struct {
	Content string `json:"content"`
}

// ApproveAgentPlanRequest selects the execution mode and starts the run.
type ApproveAgentPlanRequest struct {
	ExecutionMode string `json:"execution_mode"`
}

// UpdatePlanProgressRequest marks one plan checkbox step.
type UpdatePlanProgressRequest struct {
	StepIndex int    `json:"step_index"`
	Status    string `json:"status"`
}
