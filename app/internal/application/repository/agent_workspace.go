package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type agentWorkspaceRepository struct {
	db *gorm.DB
}

// NewAgentWorkspaceRepository creates the Agent workspace repository.
func NewAgentWorkspaceRepository(db *gorm.DB) interfaces.AgentWorkspaceRepository {
	return &agentWorkspaceRepository{db: db}
}

func (r *agentWorkspaceRepository) Create(ctx context.Context, workspace *types.AgentWorkspace) error {
	return r.db.WithContext(ctx).Create(workspace).Error
}

func (r *agentWorkspaceRepository) Get(
	ctx context.Context, tenantID uint64, userID, id string,
) (*types.AgentWorkspace, error) {
	var workspace types.AgentWorkspace
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Where("(user_id = ? OR user_id = '' OR user_id IS NULL)", userID).
		First(&workspace).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &workspace, nil
}

func (r *agentWorkspaceRepository) List(
	ctx context.Context, tenantID uint64, userID string,
) ([]*types.AgentWorkspace, error) {
	var workspaces []*types.AgentWorkspace
	err := r.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		Where("(user_id = ? OR user_id = '' OR user_id IS NULL)", userID).
		Order("updated_at DESC, created_at DESC").
		Find(&workspaces).Error
	return workspaces, err
}

func (r *agentWorkspaceRepository) Update(
	ctx context.Context, tenantID uint64, userID, id, title string,
	kbIDs, knowledgeIDs []string,
) (int64, error) {
	updates := map[string]interface{}{"updated_at": gorm.Expr("CURRENT_TIMESTAMP")}
	if title != "" {
		updates["title"] = title
	}
	if kbIDs != nil {
		updates["knowledge_base_ids"] = types.StringArray(kbIDs)
	}
	if knowledgeIDs != nil {
		updates["knowledge_ids"] = types.StringArray(knowledgeIDs)
	}
	res := r.db.WithContext(ctx).
		Model(&types.AgentWorkspace{}).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Where("(user_id = ? OR user_id = '' OR user_id IS NULL)", userID).
		Updates(updates)
	return res.RowsAffected, res.Error
}

func (r *agentWorkspaceRepository) DeleteCascade(
	ctx context.Context, tenantID uint64, userID, id string,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var sessionIDs []string
		if err := tx.Model(&types.Session{}).
			Where("tenant_id = ? AND workspace_id = ?", tenantID, id).
			Where("(user_id = ? OR user_id = '' OR user_id IS NULL)", userID).
			Pluck("id", &sessionIDs).Error; err != nil {
			return err
		}
		if len(sessionIDs) > 0 {
			if err := tx.Where("session_id IN ?", sessionIDs).Delete(&types.Message{}).Error; err != nil {
				return err
			}
			if err := tx.Where("session_id IN ?", sessionIDs).Delete(&types.AgentPendingTask{}).Error; err != nil {
				return err
			}
			if err := tx.Where("id IN ?", sessionIDs).Delete(&types.Session{}).Error; err != nil {
				return err
			}
		}
		res := tx.Where("tenant_id = ? AND id = ?", tenantID, id).
			Where("(user_id = ? OR user_id = '' OR user_id IS NULL)", userID).
			Delete(&types.AgentWorkspace{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}
