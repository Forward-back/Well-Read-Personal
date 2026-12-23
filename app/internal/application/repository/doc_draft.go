package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type docDraftRepository struct {
	db *gorm.DB
}

// NewDocumentDraftRepository creates the Markdown draft repository.
func NewDocumentDraftRepository(db *gorm.DB) interfaces.DocumentDraftRepository {
	return &docDraftRepository{db: db}
}

func (r *docDraftRepository) Get(
	ctx context.Context, tenantID uint64, userID, knowledgeID string,
) (*types.DocDraft, error) {
	var draft types.DocDraft
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND user_id = ? AND knowledge_id = ?", tenantID, userID, knowledgeID).
		First(&draft).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, interfaces.ErrDocDraftNotFound
	}
	if err != nil {
		return nil, err
	}
	return &draft, nil
}

func (r *docDraftRepository) Upsert(
	ctx context.Context, draft *types.DocDraft,
) (*types.DocDraft, error) {
	if draft == nil {
		return nil, errors.New("nil draft")
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing types.DocDraft
		findErr := tx.Where(
			"tenant_id = ? AND user_id = ? AND knowledge_id = ?",
			draft.TenantID, draft.UserID, draft.KnowledgeID,
		).First(&existing).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			if draft.ID == "" {
				draft.ID = uuid.NewString()
			}
			return tx.Create(draft).Error
		}
		if findErr != nil {
			return findErr
		}
		now := time.Now()
		if err := tx.Model(&types.DocDraft{}).
			Where("id = ?", existing.ID).
			Updates(map[string]interface{}{
				"content":                  draft.Content,
				"base_version_id":          draft.BaseVersionID,
				"conflict_content":         draft.ConflictContent,
				"conflict_base_version_id": draft.ConflictBaseVersionID,
				"conflict_version_id":      draft.ConflictVersionID,
				"conflict_created_at":      draft.ConflictCreatedAt,
				"updated_at":               now,
			}).Error; err != nil {
			return err
		}
		draft.ID = existing.ID
		draft.CreatedAt = existing.CreatedAt
		draft.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, err
	}
	return draft, nil
}

func (r *docDraftRepository) Delete(
	ctx context.Context, tenantID uint64, userID, knowledgeID string,
) error {
	return r.db.WithContext(ctx).
		Where("tenant_id = ? AND user_id = ? AND knowledge_id = ?", tenantID, userID, knowledgeID).
		Delete(&types.DocDraft{}).Error
}

func (r *docDraftRepository) DeleteByKnowledgeIDs(
	ctx context.Context, tenantID uint64, knowledgeIDs []string,
) error {
	if len(knowledgeIDs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).
		Where("tenant_id = ? AND knowledge_id IN ?", tenantID, knowledgeIDs).
		Delete(&types.DocDraft{}).Error
}

func (r *docDraftRepository) ListByTenant(
	ctx context.Context, tenantID uint64,
) ([]*types.DocDraft, error) {
	var drafts []*types.DocDraft
	err := r.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		Find(&drafts).Error
	return drafts, err
}
