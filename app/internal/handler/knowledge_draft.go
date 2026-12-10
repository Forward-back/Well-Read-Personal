package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gaze/internal/errors"
	"gaze/internal/logger"
	"gaze/internal/types"
	secutils "gaze/internal/utils"
)

// GetKnowledgeDraft returns the owner's live draft for one document.
// @Summary      获取文档草稿
// @Tags         知识文档
// @Produce      json
// @Security     Bearer
// @Router       /knowledge/{id}/draft [get]
func (h *KnowledgeHandler) GetKnowledgeDraft(c *gin.Context) {
	knowledgeID := secutils.SanitizeForLog(c.Param("id"))
	draft, err := h.draftService.Get(c.Request.Context(), knowledgeID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": draft})
}

// SaveKnowledgeDraft upserts the owner's live draft.
// @Summary      保存文档草稿
// @Tags         知识文档
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /knowledge/{id}/draft [put]
func (h *KnowledgeHandler) SaveKnowledgeDraft(c *gin.Context) {
	var req types.SaveDocDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	draft, err := h.draftService.Save(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), &req)
	if err != nil {
		c.Error(err)
		return
	}
	// Image bindings are written on upload/commit and repaired by the daily
	// asset reconcile; rebinding every autosave re-ran Resolve + INSERT per
	// reference on a 1.2s debounce.
	c.JSON(http.StatusOK, gin.H{"success": true, "data": draft})
}

// DeleteKnowledgeDraft discards the owner's live draft.
// @Summary      删除文档草稿
// @Tags         知识文档
// @Produce      json
// @Security     Bearer
// @Router       /knowledge/{id}/draft [delete]
func (h *KnowledgeHandler) DeleteKnowledgeDraft(c *gin.Context) {
	if err := h.draftService.Delete(c.Request.Context(), secutils.SanitizeForLog(c.Param("id"))); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ActivateKnowledgeDraftConflict snapshots the stale draft and loads the
// latest document into the merge editor.
// @Summary      激活草稿冲突合并
// @Tags         知识文档
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /knowledge/{id}/draft/conflict [post]
func (h *KnowledgeHandler) ActivateKnowledgeDraftConflict(c *gin.Context) {
	var req types.ActivateDocDraftConflictRequest
	_ = c.ShouldBindJSON(&req)
	result, err := h.draftService.ActivateConflict(c.Request.Context(), secutils.SanitizeForLog(c.Param("id")), &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// CommitKnowledgeDraft creates a user_edit version from the draft.
// @Summary      提交文档草稿
// @Tags         知识文档
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Router       /knowledge/{id}/draft/commit [post]
func (h *KnowledgeHandler) CommitKnowledgeDraft(c *gin.Context) {
	var req types.CommitDocDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError(err.Error()))
		return
	}
	knowledgeID := secutils.SanitizeForLog(c.Param("id"))
	content := req.Content
	if content == "" {
		if draft, err := h.draftService.Get(c.Request.Context(), knowledgeID); err == nil && draft != nil {
			content = draft.Content
		}
	}
	result, err := h.draftService.Commit(c.Request.Context(), knowledgeID, &req)
	if err != nil {
		c.Error(err)
		return
	}
	h.bindDraftAssets(c, content)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *KnowledgeHandler) bindDraftAssets(c *gin.Context, content string) {
	if h.assetService == nil || content == "" {
		return
	}
	knowledgeID := secutils.SanitizeForLog(c.Param("id"))
	tenantID, _ := types.TenantIDFromContext(c.Request.Context())
	if tenantID == 0 || h.knowledgeRepo == nil {
		return
	}
	knowledge, err := h.knowledgeRepo.GetKnowledgeByID(c.Request.Context(), tenantID, knowledgeID)
	if err != nil || knowledge == nil || knowledge.KnowledgeBaseID == "" {
		return
	}
	if _, err := h.assetService.BindContent(c.Request.Context(), knowledge.KnowledgeBaseID, knowledgeID, content); err != nil {
		logger.Warnf(c.Request.Context(), "[knowledge-asset] bind draft %s failed: %v", knowledgeID, err)
	}
}
