package types

import "time"

// DocDraft is the owner's unsaved Markdown working copy for one document.
// Drafts are stored separately from chunks and never enter retrieval.
type DocDraft struct {
	ID            string    `json:"id"              gorm:"type:varchar(36);primaryKey"`
	TenantID      uint64    `json:"tenant_id"       gorm:"index"`
	UserID        string    `json:"user_id,omitempty" gorm:"type:varchar(512)"`
	KnowledgeID   string    `json:"knowledge_id"    gorm:"type:varchar(36);index"`
	BaseVersionID string    `json:"base_version_id" gorm:"type:varchar(36);not null;default:''"`
	Content       string    `json:"content"         gorm:"type:text;not null;default:''"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TableName pins drafts to the table created by migration 14.
func (DocDraft) TableName() string { return "doc_drafts" }

// DocDraftView is the draft payload exposed to editors.
type DocDraftView struct {
	KnowledgeID   string    `json:"knowledge_id"`
	Content       string    `json:"content"`
	BaseVersionID string    `json:"base_version_id"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// SaveDocDraftRequest upserts one draft.
type SaveDocDraftRequest struct {
	Content       string `json:"content"`
	BaseVersionID string `json:"base_version_id"`
}

// CommitDocDraftRequest commits the draft (or the supplied live content).
type CommitDocDraftRequest struct {
	Content       string `json:"content"`
	BaseVersionID string `json:"base_version_id"`
	Message       string `json:"message"`
}

// DocDraftCommitResult reports the created manual-edit version.
type DocDraftCommitResult struct {
	KnowledgeID string      `json:"knowledge_id"`
	Version     *DocVersion `json:"version"`
}
