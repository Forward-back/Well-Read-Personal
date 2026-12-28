package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"gorm.io/gorm"
)

var ErrAgentPendingNotFound = errors.New("agent pending task not found")

type agentPendingRepository struct {
	db *gorm.DB
}

// NewAgentPendingRepository creates the pending-task and lineage repository.
func NewAgentPendingRepository(db *gorm.DB) interfaces.AgentPendingRepository {
	return &agentPendingRepository{db: db}
}

func (r *agentPendingRepository) Create(ctx context.Context, task *types.AgentPendingTask) error {
	return r.db.WithContext(ctx).Create(task).Error
}

func (r *agentPendingRepository) Get(
	ctx context.Context, tenantID uint64, id string,
) (*types.AgentPendingTask, error) {
	var task types.AgentPendingTask
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentPendingNotFound
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *agentPendingRepository) Save(ctx context.Context, task *types.AgentPendingTask) error {
	return r.db.WithContext(ctx).Save(task).Error
}

func (r *agentPendingRepository) CreateLineage(ctx context.Context, rows []*types.DocLineage) error {
	if len(rows) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).CreateInBatches(rows, 50).Error
}

func (r *agentPendingRepository) ListLineageByDestination(
	ctx context.Context, tenantID uint64, knowledgeID string,
) ([]*types.DocLineage, error) {
	var rows []*types.DocLineage
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND dst_knowledge_id = ?", tenantID, knowledgeID).
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *agentPendingRepository) ListExpired(
	ctx context.Context, before time.Time, limit int,
) ([]*types.AgentPendingTask, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var rows []*types.AgentPendingTask
	err := r.db.WithContext(ctx).
		Where("status = ? AND expires_at < ?", types.AgentPendingStatusPending, before).
		Order("expires_at ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (r *agentPendingRepository) ListBySession(
	ctx context.Context, tenantID uint64, sessionID string,
) ([]*types.AgentPendingTask, error) {
	sessionID = strings.TrimSpace(sessionID)
	if tenantID == 0 || sessionID == "" {
		return nil, nil
	}
	var rows []*types.AgentPendingTask
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *agentPendingRepository) ExpireIfPending(
	ctx context.Context, tenantID uint64, id string, now time.Time,
) (bool, error) {
	res := r.db.WithContext(ctx).
		Model(&types.AgentPendingTask{}).
		Where("tenant_id = ? AND id = ? AND status = ?",
			tenantID, id, types.AgentPendingStatusPending).
		Updates(map[string]interface{}{
			"status":     types.AgentPendingStatusExpired,
			"updated_at": now,
		})
	return res.RowsAffected > 0, res.Error
}

func (r *agentPendingRepository) ListOpenBySession(
	ctx context.Context, tenantID uint64, sessionID string,
) ([]*types.AgentPendingTask, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, nil
	}
	var rows []*types.AgentPendingTask
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ? AND status = ? AND expires_at > ?",
			tenantID, sessionID, types.AgentPendingStatusPending, time.Now()).
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *agentPendingRepository) FailOpenByKnowledge(
	ctx context.Context, tenantID uint64, knowledgeIDs []string, errMsg string, now time.Time,
) (int64, error) {
	if tenantID == 0 || len(knowledgeIDs) == 0 {
		return 0, nil
	}
	wanted := make(map[string]struct{}, len(knowledgeIDs))
	for _, id := range knowledgeIDs {
		if strings.TrimSpace(id) != "" {
			wanted[id] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return 0, nil
	}
	var rows []*types.AgentPendingTask
	if err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND status = ?", tenantID, types.AgentPendingStatusPending).
		Find(&rows).Error; err != nil {
		return 0, err
	}
	var ids []string
	for _, row := range rows {
		if row == nil || len(row.TargetKnowledgeIDs) == 0 {
			continue
		}
		var targets []string
		if err := json.Unmarshal(row.TargetKnowledgeIDs, &targets); err != nil {
			continue
		}
		for _, target := range targets {
			if _, ok := wanted[target]; ok {
				ids = append(ids, row.ID)
				break
			}
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	res := r.db.WithContext(ctx).
		Model(&types.AgentPendingTask{}).
		Where("tenant_id = ? AND id IN ? AND status = ?", tenantID, ids, types.AgentPendingStatusPending).
		Updates(map[string]interface{}{
			"status":     types.AgentPendingStatusFailed,
			"error":      errMsg,
			"updated_at": now,
		})
	return res.RowsAffected, res.Error
}

func (r *agentPendingRepository) DeleteLineageByKnowledge(
	ctx context.Context, tenantID uint64, knowledgeIDs []string,
) error {
	if tenantID == 0 || len(knowledgeIDs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).
		Where("tenant_id = ? AND (src_knowledge_id IN ? OR dst_knowledge_id IN ?)",
			tenantID, knowledgeIDs, knowledgeIDs).
		Delete(&types.DocLineage{}).Error
}

func (r *agentPendingRepository) ListOpenByTenant(
	ctx context.Context, tenantID uint64,
) ([]*types.AgentPendingTask, error) {
	var rows []*types.AgentPendingTask
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND status = ? AND expires_at > ?",
			tenantID, types.AgentPendingStatusPending, time.Now()).
		Order("created_at ASC").
		Find(&rows).Error
	return rows, err
}
