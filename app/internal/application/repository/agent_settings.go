package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type agentSettingsRepository struct {
	db *gorm.DB
}

// NewAgentSettingsRepository creates the Agent-workspace settings repository.
func NewAgentSettingsRepository(db *gorm.DB) interfaces.AgentSettingsRepository {
	return &agentSettingsRepository{db: db}
}

func (r *agentSettingsRepository) Get(ctx context.Context, userID string) (*types.AgentSettings, error) {
	var settings types.AgentSettings
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&settings).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &settings, nil
}

func (r *agentSettingsRepository) Upsert(ctx context.Context, settings *types.AgentSettings) error {
	if settings.StylePrompts == nil {
		settings.StylePrompts = types.AgentStylePrompts{}
	}
	return r.db.WithContext(ctx).Save(settings).Error
}

func (r *agentSettingsRepository) Delete(ctx context.Context, userID string) error {
	return r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Delete(&types.AgentSettings{}).Error
}
