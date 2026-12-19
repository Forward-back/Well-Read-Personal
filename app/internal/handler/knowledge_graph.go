package handler

import (
	stderrors "errors"
	"net/http"
	"strconv"
	"strings"

	"gaze/internal/application/repository"
	appservice "gaze/internal/application/service"
	"gaze/internal/errors"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	secutils "gaze/internal/utils"
	"github.com/gin-gonic/gin"
)

// KnowledgeGraphHandler serves the read-only relationship graph endpoints.
type KnowledgeGraphHandler struct {
	kbService   interfaces.KnowledgeBaseService
	viewService interfaces.KnowledgeGraphViewService
}

// NewKnowledgeGraphHandler creates the read-only graph handler.
func NewKnowledgeGraphHandler(
	kbService interfaces.KnowledgeBaseService,
	viewService interfaces.KnowledgeGraphViewService,
) *KnowledgeGraphHandler {
	return &KnowledgeGraphHandler{kbService: kbService, viewService: viewService}
}

func (h *KnowledgeGraphHandler) lookupKnowledgeBase(c *gin.Context) (*types.KnowledgeBase, error) {
	kbID := secutils.SanitizeForLog(c.Param("id"))
	ctx := c.Request.Context()
	if err := requireTenantAPIKeyKnowledgeBase(ctx, kbID); err != nil {
		return nil, err
	}
	kb, err := h.kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		if stderrors.Is(err, repository.ErrKnowledgeBaseNotFound) {
			return nil, errors.NewNotFoundError("knowledge base not found")
		}
		return nil, errors.NewInternalServerError("failed to load knowledge base")
	}
	if kb == nil {
		return nil, errors.NewNotFoundError("knowledge base not found")
	}
	return kb, nil
}

var knowledgeGraphValidNodeTypes = map[string]struct{}{
	types.NodeTypeCodeFile:   {},
	types.NodeTypeDoc:        {},
	types.NodeTypeDocSection: {},
}

func parseKnowledgeGraphNodeTypes(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if _, ok := knowledgeGraphValidNodeTypes[part]; !ok {
			return nil, errors.NewValidationError("invalid node_types: " + part)
		}
		if _, dup := seen[part]; dup {
			continue
		}
		seen[part] = struct{}{}
		out = append(out, part)
	}
	return out, nil
}

// GetKnowledgeGraph godoc
// @Summary      获取知识库全局关系图
// @Description  只读返回当前知识库的全局关系图（节点、边、度数、截断与回填状态）。不写数据库。
// @Tags         知识库
// @Produce      json
// @Param        id           path   string  true   "知识库 ID"
// @Param        node_types   query  string  false  "节点类型，逗号分隔：code_file,doc,doc_section；缺省全部"
// @Param        folder_path  query  string  false  "知识库相对文件夹路径前缀；空或根目录不过滤"
// @Success      200  {object}  map[string]interface{}  "关系图数据"
// @Failure      400  {object}  errors.AppError         "参数错误"
// @Failure      404  {object}  errors.AppError         "知识库不存在"
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /knowledge-bases/{id}/graph [get]
func (h *KnowledgeGraphHandler) GetKnowledgeGraph(c *gin.Context) {
	kb, err := h.lookupKnowledgeBase(c)
	if err != nil {
		c.Error(err)
		return
	}
	nodeTypes, err := parseKnowledgeGraphNodeTypes(c.Query("node_types"))
	if err != nil {
		c.Error(err)
		return
	}
	query := types.KnowledgeGraphQuery{
		NodeTypes:  nodeTypes,
		FolderPath: strings.Trim(strings.TrimSpace(c.Query("folder_path")), "/"),
	}
	view, err := h.viewService.GetGlobalGraph(c.Request.Context(), kb, query)
	if err != nil {
		c.Error(errors.NewInternalServerError("failed to load knowledge graph"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}

func parseKnowledgeGraphDepth(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return types.KnowledgeGraphLocalMinDepth, nil
	}
	depth, err := strconv.Atoi(raw)
	if err != nil || depth < types.KnowledgeGraphLocalMinDepth || depth > types.KnowledgeGraphLocalMaxDepth {
		return 0, errors.NewValidationError("invalid depth: " + raw)
	}
	return depth, nil
}

// GetKnowledgeGraphLocal godoc
// @Summary      获取关系图局部图
// @Description  只读返回以指定节点为中心的局部图（中心含摘要与精简 metadata）。depth 支持 1 或 2 跳，默认 1。
// @Tags         知识库
// @Produce      json
// @Param        id       path   string  true   "知识库 ID"
// @Param        node_id  query  string  true   "中心节点 ID"
// @Param        depth    query  int     false  "关系跳数：1 或 2，默认 1"
// @Success      200  {object}  map[string]interface{}  "局部图数据"
// @Failure      400  {object}  errors.AppError         "参数错误"
// @Failure      404  {object}  errors.AppError         "知识库或节点不存在"
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /knowledge-bases/{id}/graph/local [get]
func (h *KnowledgeGraphHandler) GetKnowledgeGraphLocal(c *gin.Context) {
	kb, err := h.lookupKnowledgeBase(c)
	if err != nil {
		c.Error(err)
		return
	}
	nodeID := strings.TrimSpace(c.Query("node_id"))
	if nodeID == "" {
		c.Error(errors.NewValidationError("node_id is required"))
		return
	}
	depth, err := parseKnowledgeGraphDepth(c.Query("depth"))
	if err != nil {
		c.Error(err)
		return
	}
	ctx := c.Request.Context()
	view, err := h.viewService.GetLocalGraph(ctx, kb, nodeID, depth)
	if err != nil {
		if stderrors.Is(err, appservice.ErrKnowledgeGraphNodeNotFound) {
			c.Error(errors.NewNotFoundError("graph node not found"))
			return
		}
		c.Error(errors.NewInternalServerError("failed to load local graph"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": view})
}
