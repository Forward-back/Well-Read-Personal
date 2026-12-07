package repository

import (
	"context"
	"errors"
	"time"

	"gaze/internal/types"
	"gorm.io/gorm"
)

// SkillUsageRepository persists successful Agent turns per skill and serves
// the aggregate queries behind the skill usage panel.
type SkillUsageRepository interface {
	Record(ctx context.Context, e *types.AgentSkillUsage) error
	// ListSince returns the usages of one skill created at or after since.
	ListSince(ctx context.Context, tenantID uint64, skillID string, since time.Time) ([]*types.AgentSkillUsage, error)
	// Latest returns the most recent usage, or nil when there is none.
	Latest(ctx context.Context, tenantID uint64, skillID string) (*types.AgentSkillUsage, error)
}

type skillUsageRepository struct {
	db *gorm.DB
}

// NewSkillUsageRepository creates the usage ledger repository.
func NewSkillUsageRepository(db *gorm.DB) SkillUsageRepository {
	return &skillUsageRepository{db: db}
}

func (r *skillUsageRepository) Record(ctx context.Context, e *types.AgentSkillUsage) error {
	return r.db.WithContext(ctx).Create(e).Error
}

func (r *skillUsageRepository) ListSince(
	ctx context.Context, tenantID uint64, skillID string, since time.Time,
) ([]*types.AgentSkillUsage, error) {
	var rows []*types.AgentSkillUsage
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND skill_id = ? AND created_at >= ?", tenantID, skillID, since).
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *skillUsageRepository) Latest(
	ctx context.Context, tenantID uint64, skillID string,
) (*types.AgentSkillUsage, error) {
	var row types.AgentSkillUsage
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND skill_id = ?", tenantID, skillID).
		Order("created_at DESC").
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
