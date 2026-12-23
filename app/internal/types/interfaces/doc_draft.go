package interfaces

import (
	"context"
	"errors"

	"gaze/internal/types"
)

// ErrDocDraftNotFound marks a missing owner draft.
var ErrDocDraftNotFound = errors.New("document draft not found")

// DocumentDraftRepository stores owner-scoped Markdown drafts.
type DocumentDraftRepository interface {
	Get(ctx context.Context, tenantID uint64, userID, knowledgeID string) (*types.DocDraft, error)
	Upsert(ctx context.Context, draft *types.DocDraft) (*types.DocDraft, error)
	Delete(ctx context.Context, tenantID uint64, userID, knowledgeID string) error
	DeleteByKnowledgeIDs(ctx context.Context, tenantID uint64, knowledgeIDs []string) error
	ListByTenant(ctx context.Context, tenantID uint64) ([]*types.DocDraft, error)
}

// DocumentDraftService owns draft autosave and explicit manual submission.
type DocumentDraftService interface {
	Get(ctx context.Context, knowledgeID string) (*types.DocDraftView, error)
	Save(ctx context.Context, knowledgeID string, req *types.SaveDocDraftRequest) (*types.DocDraftView, error)
	Delete(ctx context.Context, knowledgeID string) error
	Commit(ctx context.Context, knowledgeID string, req *types.CommitDocDraftRequest) (*types.DocDraftCommitResult, error)
	ActivateConflict(ctx context.Context, knowledgeID string, req *types.ActivateDocDraftConflictRequest) (*types.DocDraftConflictActivation, error)
}
