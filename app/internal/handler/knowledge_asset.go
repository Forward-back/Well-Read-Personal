package handler

import (
	"net/http"

	"gaze/internal/logger"
	"github.com/gin-gonic/gin"
)

const knowledgeAssetUploadMaxBytes = 10 << 20

// UploadKnowledgeAsset handles a single pasted/dropped/button-selected image.
// POST /api/v1/knowledge-bases/:id/assets (multipart field "file").
func (h *KnowledgeHandler) UploadKnowledgeAsset(c *gin.Context) {
	if h.assetService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "asset service is unavailable"})
		return
	}
	kb, _, tenantID, err := h.validateKnowledgeBaseAccess(c)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	limitUploadBody(c, knowledgeAssetUploadMaxBytes)
	file, err := c.FormFile("file")
	if err != nil || file == nil {
		if isRequestBodyTooLarge(err) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image exceeds 10MB"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	result, err := h.assetService.Upload(c.Request.Context(), kb.ID, tenantID, file)
	if err != nil {
		logger.Warnf(c.Request.Context(), "[knowledge-asset] upload kb=%s failed: %v", kb.ID, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}
