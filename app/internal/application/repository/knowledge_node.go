package repository

import (
	"context"
	"errors"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type knowledgeGraphRepository struct{ db *gorm.DB }

// NewKnowledgeGraphRepository creates the graph node/edge persistence adapter.
func NewKnowledgeGraphRepository(db *gorm.DB) interfaces.KnowledgeGraphRepository {
	return &knowledgeGraphRepository{db: db}
}

func (r *knowledgeGraphRepository) CreateNode(ctx context.Context, node *types.KnowledgeNode) error {
	return r.db.WithContext(ctx).Create(node).Error
}

func (r *knowledgeGraphRepository) GetNode(ctx context.Context, id string) (*types.KnowledgeNode, error) {
	var node types.KnowledgeNode
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&node).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &node, err
}

func (r *knowledgeGraphRepository) ListNodesByIDs(
	ctx context.Context, tenantID uint64, ids []string,
) ([]*types.KnowledgeNode, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var nodes []*types.KnowledgeNode
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id IN ?", tenantID, ids).
		Find(&nodes).Error
	return nodes, err
}

func (r *knowledgeGraphRepository) ListNodesByKnowledgeBase(
	ctx context.Context, tenantID uint64, kbID string, nodeType string,
) ([]*types.KnowledgeNode, error) {
	query := r.db.WithContext(ctx).
		Where("tenant_id = ? AND knowledge_base_id = ?", tenantID, kbID)
	if nodeType != "" {
		query = query.Where("node_type = ?", nodeType)
	}
	var nodes []*types.KnowledgeNode
	err := query.Order("node_type, path, id").Find(&nodes).Error
	return nodes, err
}

func (r *knowledgeGraphRepository) ListNodesByKnowledgeIDs(
	ctx context.Context, tenantID uint64, knowledgeIDs []string,
) ([]*types.KnowledgeNode, error) {
	if len(knowledgeIDs) == 0 {
		return nil, nil
	}
	var nodes []*types.KnowledgeNode
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND knowledge_id IN ?", tenantID, knowledgeIDs).
		Order("node_type, path, id").
		Find(&nodes).Error
	return nodes, err
}

// ReplaceNodes atomically drops outgoing edges and nodes for the supplied
// knowledge rows, then inserts the new node set. Incoming edges from other
// knowledge rows are left alone; expansion only walks edges whose target node
// still exists, and a later rebuild of the source row replaces them.
func (r *knowledgeGraphRepository) ReplaceNodes(
	ctx context.Context, tenantID uint64, kbID string, knowledgeIDs []string, nodes []*types.KnowledgeNode,
) error {
	if len(knowledgeIDs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var oldIDs []string
		if err := tx.Model(&types.KnowledgeNode{}).
			Where("tenant_id = ? AND knowledge_id IN ?", tenantID, knowledgeIDs).
			Pluck("id", &oldIDs).Error; err != nil {
			return err
		}
		if len(oldIDs) > 0 {
			if err := tx.Where("tenant_id = ? AND from_node_id IN ?", tenantID, oldIDs).
				Delete(&types.KnowledgeEdge{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("tenant_id = ? AND knowledge_id IN ?", tenantID, knowledgeIDs).
			Delete(&types.KnowledgeNode{}).Error; err != nil {
			return err
		}
		if len(nodes) == 0 {
			return nil
		}
		return tx.CreateInBatches(nodes, 100).Error
	})
}

func (r *knowledgeGraphRepository) DeleteByKnowledge(
	ctx context.Context, tenantID uint64, knowledgeID string,
) ([]string, error) {
	var ids []string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&types.KnowledgeNode{}).
			Where("tenant_id = ? AND knowledge_id = ?", tenantID, knowledgeID).
			Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.Where("tenant_id = ? AND (from_node_id IN ? OR to_node_id IN ?)", tenantID, ids, ids).
			Delete(&types.KnowledgeEdge{}).Error; err != nil {
			return err
		}
		return tx.Where("tenant_id = ? AND knowledge_id = ?", tenantID, knowledgeID).
			Delete(&types.KnowledgeNode{}).Error
	})
	return ids, err
}

func (r *knowledgeGraphRepository) DeleteByKnowledgeBase(
	ctx context.Context, tenantID uint64, kbID string,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id = ? AND knowledge_base_id = ?", tenantID, kbID).
			Delete(&types.KnowledgeEdge{}).Error; err != nil {
			return err
		}
		return tx.Where("tenant_id = ? AND knowledge_base_id = ?", tenantID, kbID).
			Delete(&types.KnowledgeNode{}).Error
	})
}

func (r *knowledgeGraphRepository) edgeList(
	ctx context.Context, tenantID uint64, column string, nodeIDs, edgeTypes []string,
) ([]*types.KnowledgeEdge, error) {
	if len(nodeIDs) == 0 {
		return nil, nil
	}
	query := r.db.WithContext(ctx).
		Where("tenant_id = ? AND "+column+" IN ?", tenantID, nodeIDs)
	if len(edgeTypes) > 0 {
		query = query.Where("edge_type IN ?", edgeTypes)
	}
	var edges []*types.KnowledgeEdge
	err := query.Find(&edges).Error
	return edges, err
}

func (r *knowledgeGraphRepository) ListEdgesFrom(
	ctx context.Context, tenantID uint64, nodeIDs []string, edgeTypes []string,
) ([]*types.KnowledgeEdge, error) {
	return r.edgeList(ctx, tenantID, "from_node_id", nodeIDs, edgeTypes)
}

func (r *knowledgeGraphRepository) ListEdgesTo(
	ctx context.Context, tenantID uint64, nodeIDs []string, edgeTypes []string,
) ([]*types.KnowledgeEdge, error) {
	return r.edgeList(ctx, tenantID, "to_node_id", nodeIDs, edgeTypes)
}

func (r *knowledgeGraphRepository) ReplaceEdgesFrom(
	ctx context.Context, tenantID uint64, fromNodeIDs []string, edges []*types.KnowledgeEdge,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(fromNodeIDs) > 0 {
			if err := tx.Where("tenant_id = ? AND from_node_id IN ?", tenantID, fromNodeIDs).
				Delete(&types.KnowledgeEdge{}).Error; err != nil {
				return err
			}
		}
		if len(edges) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(edges, 100).Error
	})
}

func (r *knowledgeGraphRepository) UpsertEdges(ctx context.Context, edges []*types.KnowledgeEdge) error {
	if len(edges) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(edges, 100).Error
}

func (r *knowledgeGraphRepository) UpdateCardSync(
	ctx context.Context, id, status, errMsg string,
) error {
	return r.db.WithContext(ctx).Model(&types.KnowledgeNode{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{"card_sync_status": status, "card_sync_error": errMsg}).
		Error
}

func (r *knowledgeGraphRepository) CountIncoming(
	ctx context.Context, tenantID uint64, toNodeID, edgeType string,
) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&types.KnowledgeEdge{}).
		Where("tenant_id = ? AND to_node_id = ?", tenantID, toNodeID)
	if edgeType != "" {
		query = query.Where("edge_type = ?", edgeType)
	}
	err := query.Count(&count).Error
	return count, err
}
