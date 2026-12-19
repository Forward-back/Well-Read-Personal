package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type codeSourceSyncTaskRepository struct{ db *gorm.DB }

// NewCodeSourceSyncTaskRepository creates the code-source sync task repository.
func NewCodeSourceSyncTaskRepository(db *gorm.DB) interfaces.CodeSourceSyncTaskRepository {
	return &codeSourceSyncTaskRepository{db: db}
}

func (r *codeSourceSyncTaskRepository) Create(ctx context.Context, task *types.CodeSourceSyncTask) error {
	return r.db.WithContext(ctx).Create(task).Error
}

func (r *codeSourceSyncTaskRepository) GetByID(
	ctx context.Context, tenantID uint64, id string,
) (*types.CodeSourceSyncTask, error) {
	var task types.CodeSourceSyncTask
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *codeSourceSyncTaskRepository) FindActive(
	ctx context.Context, tenantID uint64, kbID, sourceKey string,
) (*types.CodeSourceSyncTask, error) {
	var task types.CodeSourceSyncTask
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND knowledge_base_id = ? AND source_key = ? AND status IN ?",
			tenantID, kbID, sourceKey,
			[]string{types.CodeSourceTaskPending, types.CodeSourceTaskRunning}).
		Order("created_at ASC").
		First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *codeSourceSyncTaskRepository) GetLatestForKB(
	ctx context.Context, tenantID uint64, kbID string,
) (*types.CodeSourceSyncTask, error) {
	var task types.CodeSourceSyncTask
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND knowledge_base_id = ?", tenantID, kbID).
		Order("created_at DESC").
		First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *codeSourceSyncTaskRepository) Update(ctx context.Context, task *types.CodeSourceSyncTask) error {
	return r.db.WithContext(ctx).Save(task).Error
}

func (r *codeSourceSyncTaskRepository) TouchHeartbeat(ctx context.Context, id string, at time.Time) error {
	return r.db.WithContext(ctx).Model(&types.CodeSourceSyncTask{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{"heartbeat_at": at, "updated_at": at}).Error
}
