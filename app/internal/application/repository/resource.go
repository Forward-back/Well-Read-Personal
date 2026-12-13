package repository

import (
	"context"
	"errors"
	"time"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type resourceRepository struct{ db *gorm.DB }

// NewResourceRepository creates the persistence adapter for resource metadata.
func NewResourceRepository(db *gorm.DB) interfaces.ResourceRepository {
	return &resourceRepository{db: db}
}

func (r *resourceRepository) Create(ctx context.Context, resource *types.StoredResource) error {
	return r.db.WithContext(ctx).Create(resource).Error
}

func (r *resourceRepository) GetByID(ctx context.Context, id string) (*types.StoredResource, error) {
	var resource types.StoredResource
	err := r.db.WithContext(ctx).Where("id = ? AND state = ?", id, types.ResourceStateActive).First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

func (r *resourceRepository) UpdateKBID(ctx context.Context, id, kbID string) error {
	return r.db.WithContext(ctx).Model(&types.StoredResource{}).
		Where("id = ? AND state = ?", id, types.ResourceStateActive).
		Update("kb_id", kbID).Error
}

func (r *resourceRepository) GetByHandle(ctx context.Context, handle string) (*types.StoredResource, error) {
	var resource types.StoredResource
	err := r.db.WithContext(ctx).
		Where("handle = ? AND state = ?", handle, types.ResourceStateActive).
		First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

func (r *resourceRepository) GetByTenantLocation(
	ctx context.Context,
	tenantID uint64,
	locationHash string,
) (*types.StoredResource, error) {
	var resource types.StoredResource
	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND location_hash = ? AND state = ?",
			tenantID,
			locationHash,
			types.ResourceStateActive,
		).
		First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

func (r *resourceRepository) MarkDeleted(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Model(&types.StoredResource{}).Where("id = ?", id).
		Updates(map[string]interface{}{"state": types.ResourceStateDeleted, "deleted_at": time.Now()}).Error
}

func (r *resourceRepository) CreateBinding(ctx context.Context, binding *types.ResourceBinding) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(binding).Error
}

// DeleteBinding removes one owner's claim on a resource. Deleting a claim that
// was never recorded is not an error: callers release optimistically, from a
// content scan that cannot know which references were bound.
func (r *resourceRepository) DeleteBinding(ctx context.Context, resourceID, ownerType, ownerID string) error {
	return r.db.WithContext(ctx).
		Where("resource_id = ? AND owner_type = ? AND owner_id = ?", resourceID, ownerType, ownerID).
		Delete(&types.ResourceBinding{}).Error
}

// ReleaseBinding removes one relation only, leaving source_file/extracted_image
// and artifact claims intact. Daily asset reconciliation must use this method.
func (r *resourceRepository) ReleaseBinding(
	ctx context.Context, resourceID, ownerType, ownerID, relation string,
) error {
	return r.db.WithContext(ctx).
		Where("resource_id = ? AND owner_type = ? AND owner_id = ? AND relation = ?",
			resourceID, ownerType, ownerID, relation).
		Delete(&types.ResourceBinding{}).Error
}

func (r *resourceRepository) ListBindingsByOwner(
	ctx context.Context, tenantID uint64, ownerType, ownerID, relation string,
) ([]*types.ResourceBinding, error) {
	query := r.db.WithContext(ctx).
		Where("tenant_id = ? AND owner_type = ? AND owner_id = ?", tenantID, ownerType, ownerID)
	if relation != "" {
		query = query.Where("relation = ?", relation)
	}
	var bindings []*types.ResourceBinding
	err := query.Find(&bindings).Error
	return bindings, err
}

func (r *resourceRepository) FindActiveImage(
	ctx context.Context, tenantID uint64, kbID, contentHash string,
) (*types.StoredResource, error) {
	if tenantID == 0 || kbID == "" || contentHash == "" {
		return nil, nil
	}
	var resource types.StoredResource
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND kb_id = ? AND content_hash = ? AND kind = ? AND state = ?",
			tenantID, kbID, contentHash, "image", types.ResourceStateActive).
		Order("created_at").
		First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

// ListActiveByKB returns active assets owned by one knowledge base.
func (r *resourceRepository) ListActiveByKB(
	ctx context.Context, tenantID uint64, kbID string,
) ([]*types.StoredResource, error) {
	if tenantID == 0 || kbID == "" {
		return nil, nil
	}
	var resources []*types.StoredResource
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND kb_id = ? AND state = ?", tenantID, kbID, types.ResourceStateActive).
		Find(&resources).Error
	return resources, err
}

// ListAssetGroups returns the distinct non-empty image groups of one KB.
func (r *resourceRepository) ListAssetGroups(
	ctx context.Context, tenantID uint64, kbID string,
) ([]string, error) {
	if tenantID == 0 || kbID == "" {
		return nil, nil
	}
	var groups []string
	err := r.db.WithContext(ctx).
		Model(&types.StoredResource{}).
		Where("tenant_id = ? AND kb_id = ? AND kind = ? AND state = ? AND asset_group <> ''",
			tenantID, kbID, "image", types.ResourceStateActive).
		Distinct().
		Pluck("asset_group", &groups).Error
	return groups, err
}

// DeleteBindingsByKB removes every binding whose resource is owned by the KB.
// The KB-delete task calls this before marking the resource rows deleted, so a
// soft-deleted KB cannot leave permanent attachment claims behind.
func (r *resourceRepository) DeleteBindingsByKB(
	ctx context.Context, tenantID uint64, kbID string,
) error {
	if tenantID == 0 || kbID == "" {
		return nil
	}
	return r.db.WithContext(ctx).
		Where("tenant_id = ? AND resource_id IN (?)",
			tenantID,
			r.db.Model(&types.StoredResource{}).Select("id").
				Where("tenant_id = ? AND kb_id = ?", tenantID, kbID),
		).
		Delete(&types.ResourceBinding{}).Error
}

// ListOrphanImages lists active knowledge images older than the grace period
// with no binding of any relation. Scoped cleanup then decides whether bytes
// may be deleted.
func (r *resourceRepository) ListOrphanImages(
	ctx context.Context, tenantID uint64, olderThan time.Time,
) ([]*types.StoredResource, error) {
	var resources []*types.StoredResource
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND kind = ? AND state = ? AND kb_id IS NOT NULL AND kb_id <> '' AND created_at < ?",
			tenantID, "image", types.ResourceStateActive, olderThan).
		Where("NOT EXISTS (SELECT 1 FROM resource_bindings b WHERE b.resource_id = resources.id)").
		Find(&resources).Error
	return resources, err
}

// ReleaseMissingKnowledgeBindings removes attachment claims whose knowledge
// row no longer exists at all (purged/hard-deleted). Trashed rows keep their
// bindings on purpose.
func (r *resourceRepository) ReleaseMissingKnowledgeBindings(
	ctx context.Context, tenantID uint64,
) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("tenant_id = ? AND owner_type = ? AND relation = ?",
			tenantID, types.ResourceOwnerKnowledge, types.ResourceRelationAttachment).
		Where("NOT EXISTS (SELECT 1 FROM knowledges k WHERE k.id = resource_bindings.owner_id AND k.tenant_id = resource_bindings.tenant_id)").
		Delete(&types.ResourceBinding{})
	return res.RowsAffected, res.Error
}

func (r *resourceRepository) CountBindings(ctx context.Context, resourceID string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&types.ResourceBinding{}).
		Where("resource_id = ?", resourceID).
		Count(&count).Error
	return count, err
}
