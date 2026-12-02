package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"gorm.io/gorm"
)

var ErrAgentPlanNotFound = errors.New("agent plan not found")

type agentPlanRepository struct {
	db *gorm.DB
}

// NewAgentPlanRepository creates the plan index repository.
func NewAgentPlanRepository(db *gorm.DB) interfaces.AgentPlanRepository {
	return &agentPlanRepository{db: db}
}

func (r *agentPlanRepository) Create(ctx context.Context, plan *types.AgentPlan) error {
	return r.db.WithContext(ctx).Create(plan).Error
}

func (r *agentPlanRepository) Get(
	ctx context.Context, tenantID uint64, userID, id string,
) (*types.AgentPlan, error) {
	var plan types.AgentPlan
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ? AND (user_id = '' OR user_id = ?)", tenantID, id, strings.TrimSpace(userID)).
		First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentPlanNotFound
	}
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *agentPlanRepository) GetActiveDraft(
	ctx context.Context, tenantID uint64, userID, sessionID string,
) (*types.AgentPlan, error) {
	var plan types.AgentPlan
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ? AND status = ? AND (user_id = '' OR user_id = ?)",
			tenantID, sessionID, types.AgentPlanStatusDraft, strings.TrimSpace(userID)).
		Order("created_at DESC").
		First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *agentPlanRepository) GetLatestExecutable(
	ctx context.Context, tenantID uint64, userID, sessionID string,
) (*types.AgentPlan, error) {
	var plan types.AgentPlan
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ? AND status IN ? AND (user_id = '' OR user_id = ?)",
			tenantID, sessionID,
			[]string{types.AgentPlanStatusApproved, types.AgentPlanStatusExecuting, types.AgentPlanStatusPaused},
			strings.TrimSpace(userID)).
		Order("updated_at DESC").
		First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *agentPlanRepository) ListBySession(
	ctx context.Context, tenantID uint64, userID, sessionID string,
) ([]*types.AgentPlan, error) {
	var rows []*types.AgentPlan
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ? AND (user_id = '' OR user_id = ?)",
			tenantID, sessionID, strings.TrimSpace(userID)).
		Order("created_at DESC").
		Find(&rows).Error
	return rows, err
}

func (r *agentPlanRepository) Save(ctx context.Context, plan *types.AgentPlan) error {
	if plan == nil {
		return nil
	}
	plan.UpdatedAt = time.Now()
	return r.db.WithContext(ctx).Save(plan).Error
}

func (r *agentPlanRepository) SetPausedBySession(
	ctx context.Context, tenantID uint64, userID, sessionID string,
) (int64, error) {
	res := r.db.WithContext(ctx).
		Model(&types.AgentPlan{}).
		Where("tenant_id = ? AND session_id = ? AND status = ? AND (user_id = '' OR user_id = ?)",
			tenantID, sessionID, types.AgentPlanStatusExecuting, strings.TrimSpace(userID)).
		Updates(map[string]interface{}{"status": types.AgentPlanStatusPaused, "updated_at": time.Now()})
	return res.RowsAffected, res.Error
}

func (r *agentPlanRepository) DeleteBySession(
	ctx context.Context, tenantID uint64, userID, sessionID string,
) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ? AND (user_id = '' OR user_id = ?)",
			tenantID, sessionID, strings.TrimSpace(userID)).
		Delete(&types.AgentPlan{})
	return res.RowsAffected, res.Error
}
