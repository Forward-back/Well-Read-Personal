package repository

import (
	"context"
	"errors"
	"strings"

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

// ReplaceGraph atomically replaces the graph rows owned by the supplied
// knowledge rows in one transaction: outgoing edges of the previous and next
// node sets are dropped, the old nodes are deleted, then the new nodes and
// edges are inserted. Incoming edges from other knowledge rows are left alone;
// expansion only walks edges whose target node still exists, and a later
// rebuild of the source row replaces them.
func (r *knowledgeGraphRepository) ReplaceGraph(
	ctx context.Context, tenantID uint64, kbID string, knowledgeIDs []string,
	nodes []*types.KnowledgeNode, edges []*types.KnowledgeEdge,
) error {
	if len(knowledgeIDs) == 0 && len(nodes) == 0 && len(edges) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var oldIDs []string
		if len(knowledgeIDs) > 0 {
			if err := tx.Model(&types.KnowledgeNode{}).
				Where("tenant_id = ? AND knowledge_id IN ?", tenantID, knowledgeIDs).
				Pluck("id", &oldIDs).Error; err != nil {
				return err
			}
		}
		dropIDs := make([]string, 0, len(oldIDs)+len(nodes))
		dropIDs = append(dropIDs, oldIDs...)
		for _, node := range nodes {
			if node != nil && node.ID != "" {
				dropIDs = append(dropIDs, node.ID)
			}
		}
		if len(dropIDs) > 0 {
			if err := tx.Where("tenant_id = ? AND from_node_id IN ?", tenantID, dropIDs).
				Delete(&types.KnowledgeEdge{}).Error; err != nil {
				return err
			}
		}
		if len(knowledgeIDs) > 0 {
			if err := tx.Where("tenant_id = ? AND knowledge_id IN ?", tenantID, knowledgeIDs).
				Delete(&types.KnowledgeNode{}).Error; err != nil {
				return err
			}
		}
		if len(nodes) > 0 {
			if err := tx.CreateInBatches(nodes, 100).Error; err != nil {
				return err
			}
		}
		if len(edges) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(edges, 100).Error; err != nil {
				return err
			}
		}
		return nil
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

// graphNodeJoin keeps nodes without a live knowledge row visible; the
// companion graphNodeAlive predicate hides nodes whose knowledge row exists
// but is soft-deleted.
const graphNodeJoin = "LEFT JOIN knowledges k ON k.id = n.knowledge_id AND k.tenant_id = n.tenant_id"

const graphNodeAlive = "(k.id IS NULL OR k.deleted_at IS NULL)"

const graphNodeSlimSelect = `n.id AS id, n.node_type AS node_type, COALESCE(n.parent_id, '') AS parent_id,
	n.title AS title, n.path AS path, n.size_bytes AS size_bytes, n.line_count AS line_count,
	COALESCE(n.knowledge_id, '') AS knowledge_id,
	COALESCE(k.file_name, '') AS file_name, COALESCE(k.folder_id, '') AS folder_id,
	COALESCE(k.folder_path, '') AS folder_path`

func escapeGraphFolderLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *knowledgeGraphRepository) ListGraphNodes(
	ctx context.Context, tenantID uint64, kbID string, nodeTypes []string, folderPath string,
) ([]*types.KnowledgeGraphNodeRow, error) {
	query := r.db.WithContext(ctx).Table("knowledge_nodes AS n").
		Select(graphNodeSlimSelect).
		Joins(graphNodeJoin).
		Where("n.tenant_id = ? AND n.knowledge_base_id = ?", tenantID, kbID).
		Where(graphNodeAlive)
	if len(nodeTypes) > 0 {
		query = query.Where("n.node_type IN ?", nodeTypes)
	}
	if folderPath = strings.Trim(folderPath, "/"); folderPath != "" {
		query = query.Where(`(k.folder_path = ? OR k.folder_path LIKE ? ESCAPE '\')`,
			folderPath, escapeGraphFolderLike(folderPath)+"/%")
	}
	var rows []*types.KnowledgeGraphNodeRow
	err := query.Order("n.id").Find(&rows).Error
	return rows, err
}

func (r *knowledgeGraphRepository) GetGraphNodeDetail(
	ctx context.Context, tenantID uint64, kbID, nodeID string,
) (*types.KnowledgeGraphNodeRow, error) {
	var rows []*types.KnowledgeGraphNodeRow
	err := r.db.WithContext(ctx).Table("knowledge_nodes AS n").
		Select(graphNodeSlimSelect+`,
			n.card_summary AS card_summary, n.card_summary_source AS card_summary_source,
			n.metadata AS metadata`).
		Joins(graphNodeJoin).
		Where("n.tenant_id = ? AND n.knowledge_base_id = ? AND n.id = ?", tenantID, kbID, nodeID).
		Where(graphNodeAlive).
		Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

func (r *knowledgeGraphRepository) ListEdgesByKnowledgeBase(
	ctx context.Context, tenantID uint64, kbID string,
) ([]*types.KnowledgeEdge, error) {
	var edges []*types.KnowledgeEdge
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND knowledge_base_id = ?", tenantID, kbID).
		Order("from_node_id, to_node_id, edge_type").
		Find(&edges).Error
	return edges, err
}

func (r *knowledgeGraphRepository) CountKnowledgeParseStatuses(
	ctx context.Context, tenantID uint64, kbID string,
) (int64, int64, error) {
	var row struct {
		Pending int64 `gorm:"column:pending"`
		Failed  int64 `gorm:"column:failed"`
	}
	err := r.db.WithContext(ctx).Table("knowledges").
		Select(`COALESCE(SUM(CASE WHEN parse_status IN ('pending','processing','finalizing') THEN 1 ELSE 0 END), 0) AS pending,
			COALESCE(SUM(CASE WHEN parse_status = 'failed' THEN 1 ELSE 0 END), 0) AS failed`).
		Where("tenant_id = ? AND knowledge_base_id = ? AND deleted_at IS NULL", tenantID, kbID).
		Scan(&row).Error
	return row.Pending, row.Failed, err
}
