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
	// Conflict snapshot preserves the original draft after an external change
	// so the merge panel survives refreshes and tab switches.
	ConflictContent       string     `json:"conflict_content"         gorm:"type:text;not null;default:''"`
	ConflictBaseVersionID string     `json:"conflict_base_version_id" gorm:"type:varchar(36);not null;default:''"`
	ConflictVersionID     string     `json:"conflict_version_id"      gorm:"type:varchar(36);not null;default:''"`
	ConflictCreatedAt     *time.Time `json:"conflict_created_at,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// TableName pins drafts to the table created by migration 14.
func (DocDraft) TableName() string { return "doc_drafts" }

// DocDraftView is the draft payload exposed to editors.
type DocDraftView struct {
	KnowledgeID   string               `json:"knowledge_id"`
	Content       string               `json:"content"`
	BaseVersionID string               `json:"base_version_id"`
	UpdatedAt     time.Time            `json:"updated_at"`
	Locked        bool                 `json:"locked"`
	LatestVersionID    string          `json:"latest_version_id,omitempty"`
	LatestVersionLabel string          `json:"latest_version_label,omitempty"`
	Conflict      *DocDraftConflictView `json:"conflict,omitempty"`
}

// DocDraftConflictView is the preserved original draft after an external
// change. Content is only returned to the owner's editor.
type DocDraftConflictView struct {
	Content       string    `json:"content"`
	BaseVersionID string    `json:"base_version_id"`
	VersionID     string    `json:"version_id"`
	CreatedAt     time.Time `json:"created_at"`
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

// ActivateDocDraftConflictRequest is empty today; the server reads the latest
// version itself.
type ActivateDocDraftConflictRequest struct {
	// KeepLatest is reserved for future merge strategies; false is the only
	// supported value.
	KeepLatest bool `json:"keep_latest,omitempty"`
}

// DocDraftConflictActivation is returned after the draft snapshot is moved
// into the conflict columns and the editor should load the latest content.
type DocDraftConflictActivation struct {
	Draft          *DocDraftView `json:"draft"`
	LatestContent  string        `json:"latest_content"`
	LatestVersion  *DocVersion   `json:"latest_version"`
	Conflict       *DocDraftConflictView `json:"conflict"`
}

// DocDraftCommitResult reports the created manual-edit version.
type DocDraftCommitResult struct {
	KnowledgeID string      `json:"knowledge_id"`
	Version     *DocVersion `json:"version"`
}
