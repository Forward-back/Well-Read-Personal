package repository

import (
	"context"
	"errors"
	"time"

	"gaze/internal/types"
	"gorm.io/gorm"
)

// TenantSkillRepository persists workspace skill definitions.
type TenantSkillRepository interface {
	// CreateCatalog inserts a tenant-level skill definition.
	CreateCatalog(ctx context.Context, e *types.TenantSkillCatalogEntity) error
	// GetCatalog returns nil when the row is missing or belongs to another workspace.
	GetCatalog(ctx context.Context, tenantID uint64, catalogID string) (*types.TenantSkillCatalogEntity, error)
	// GetCatalogByName scopes lookup by workspace because names are unique per tenant.
	GetCatalogByName(ctx context.Context, tenantID uint64, name string) (*types.TenantSkillCatalogEntity, error)
	// ListCatalogsByTenant returns every live catalog row of one workspace.
	ListCatalogsByTenant(ctx context.Context, tenantID uint64) ([]*types.TenantSkillCatalogEntity, error)
	// UpdateCatalog writes mutable definition fields (bundle, description, version).
	UpdateCatalog(ctx context.Context, e *types.TenantSkillCatalogEntity) error
	// DeleteCatalog soft-deletes a definition.
	DeleteCatalog(ctx context.Context, tenantID uint64, catalogID string) error
}

type tenantSkillRepository struct{ db *gorm.DB }

// NewTenantSkillRepository returns a GORM-backed implementation.
func NewTenantSkillRepository(db *gorm.DB) TenantSkillRepository {
	return &tenantSkillRepository{db: db}
}

func (r *tenantSkillRepository) CreateCatalog(ctx context.Context, e *types.TenantSkillCatalogEntity) error {
	return r.db.WithContext(ctx).Create(e).Error
}

func (r *tenantSkillRepository) GetCatalog(
	ctx context.Context, tenantID uint64, catalogID string,
) (*types.TenantSkillCatalogEntity, error) {
	var e types.TenantSkillCatalogEntity
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, catalogID).
		First(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *tenantSkillRepository) GetCatalogByName(
	ctx context.Context, tenantID uint64, name string,
) (*types.TenantSkillCatalogEntity, error) {
	var e types.TenantSkillCatalogEntity
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND name = ?", tenantID, name).
		First(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *tenantSkillRepository) ListCatalogsByTenant(
	ctx context.Context, tenantID uint64,
) ([]*types.TenantSkillCatalogEntity, error) {
	var list []*types.TenantSkillCatalogEntity
	err := r.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		Order("created_at ASC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *tenantSkillRepository) UpdateCatalog(ctx context.Context, e *types.TenantSkillCatalogEntity) error {
	return r.db.WithContext(ctx).
		Model(&types.TenantSkillCatalogEntity{}).
		Where("tenant_id = ? AND id = ?", e.TenantID, e.ID).
		Updates(map[string]any{
			"name":          e.Name,
			"version":       e.Version,
			"description":   e.Description,
			"instructions":  e.Instructions,
			"bundle_ref":    e.BundleRef,
			"bundle_sha256": e.BundleSHA256,
			"enabled":       e.Enabled,
			"updated_at":    time.Now(),
		}).Error
}

func (r *tenantSkillRepository) DeleteCatalog(ctx context.Context, tenantID uint64, catalogID string) error {
	return r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, catalogID).
		Delete(&types.TenantSkillCatalogEntity{}).Error
}
