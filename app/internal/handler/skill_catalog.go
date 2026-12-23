package handler

import (
	"bytes"
	stderrors "errors"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"

	apperrors "gaze/internal/errors"
	"gaze/internal/types"
	secutils "gaze/internal/utils"
)

// UpdateCatalog edits the skill definition. The route applies RequireSkillEdit,
// so managers and per-skill granted editors can update instructions.
func (h *SkillHandler) UpdateCatalog(c *gin.Context) {
	if h.catalog == nil {
		_ = c.Error(apperrors.NewInternalServerError("skill catalog is not configured"))
		return
	}
	var req struct {
		Name         *string `json:"name"`
		Version      *string `json:"version"`
		Description  *string `json:"description"`
		Instructions *string `json:"instructions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	entity, err := h.catalog.UpdateCatalogDefinition(
		c.Request.Context(), sandboxConfigTenantID(c), c.Param("id"),
		req.Name, req.Version, req.Description, req.Instructions,
	)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"id": entity.ID, "name": entity.Name, "version": entity.Version,
		"description": entity.Description, "enabled": entity.Enabled,
	}})
}

// SetCatalogEnabled toggles whether a skill is selectable for QA.
func (h *SkillHandler) SetCatalogEnabled(c *gin.Context) {
	if h.catalog == nil {
		_ = c.Error(apperrors.NewInternalServerError("skill catalog is not configured"))
		return
	}
	var req struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	if err := h.catalog.SetCatalogEnabled(
		c.Request.Context(), sandboxConfigTenantID(c), c.Param("id"), *req.Enabled,
	); err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ListSelectableCatalog returns enabled skills for the chat selector. Unlike
// /skills/catalog it is available to every member: selecting a skill for a
// question is not editing it.
func (h *SkillHandler) ListSelectableCatalog(c *gin.Context) {
	if h.catalog == nil {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": []any{}})
		return
	}
	rows, err := h.catalog.ListSelectableCatalog(c.Request.Context(), sandboxConfigTenantID(c))
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rows})
}

// ListCatalog godoc
// @Summary      List workspace skills
// @Description  Returns every skill definition in this workspace.
// @Tags         Skills
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /skills/catalog [get]
func (h *SkillHandler) ListCatalog(c *gin.Context) {
	if h.catalog == nil {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": []any{}})
		return
	}
	rows, err := h.catalog.ListCatalog(c.Request.Context(), sandboxConfigTenantID(c))
	if err != nil {
		_ = c.Error(err)
		return
	}
	// The personal edition has a single owner, who can edit every skill.
	for i := range rows {
		rows[i].CanEdit = true
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rows})
}

// GetCatalogFile godoc
// @Summary      Read a catalog skill file
// @Description  Returns the prompt instructions stored for a catalog skill.
// @Tags         Skills
// @Produce      json
// @Param        id    path   string  true   "Catalog skill ID"
// @Param        path  query  string  false  "File path (SKILL.md)"
// @Success      200   {object}  map[string]interface{}
// @Security     Bearer
// @Router       /skills/catalog/{id}/files/content [get]
func (h *SkillHandler) GetCatalogFile(c *gin.Context) {
	if h.catalog == nil {
		_ = c.Error(apperrors.NewInternalServerError("skill catalog is not configured"))
		return
	}
	requestedPath := strings.TrimPrefix(strings.TrimSpace(c.Query("path")), "/")
	if requestedPath == "" {
		requestedPath = "SKILL.md"
	}
	if requestedPath != "SKILL.md" {
		_ = c.Error(apperrors.NewNotFoundError("技能文件不存在"))
		return
	}
	entity, err := h.catalog.GetCatalogDefinition(
		c.Request.Context(), sandboxConfigTenantID(c), c.Param("id"),
	)
	if err != nil {
		_ = c.Error(err)
		return
	}
	content := entity.Instructions
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"path":     "SKILL.md",
		"size":     len(content),
		"encoding": "utf-8",
		"content":  content,
	}})
}

// RegisterCatalog godoc
// @Summary      Add a skill to the workspace catalog
// @Description  Records a prompt-only skill. Multipart field "file" takes a single SKILL.md (zip kept for compatibility); JSON {name,description,version,instructions} creates one from the online editor.
// @Tags         Skills
// @Accept       json
// @Accept       multipart/form-data
// @Produce      json
// @Success      201  {object}  map[string]interface{}
// @Router       /skills/catalog [post]
func (h *SkillHandler) RegisterCatalog(c *gin.Context) {
	if h.catalog == nil {
		_ = c.Error(apperrors.NewInternalServerError("skill catalog is not configured"))
		return
	}
	maxBytes := secutils.GetMaxSkillBundleSize()
	limitSkillUploadBody(c, maxBytes)

	if strings.HasPrefix(c.ContentType(), "application/json") {
		h.registerCatalogFromSource(c)
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		if isRequestBodyTooLarge(err) {
			_ = c.Error(skillTooLargeError())
			return
		}
		_ = c.Error(apperrors.NewBadRequestError("file is required"))
		return
	}
	defer func() { _ = file.Close() }()
	if header.Size > maxBytes {
		_ = c.Error(skillTooLargeError())
		return
	}
	archive, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		_ = c.Error(apperrors.NewBadRequestError("failed to read the uploaded skill bundle"))
		return
	}
	if int64(len(archive)) > maxBytes {
		_ = c.Error(skillTooLargeError())
		return
	}

	var cat *types.TenantSkillCatalogEntity
	if isZipArchive(archive) {
		cat, err = h.catalog.RegisterCatalogFromArchive(
			c.Request.Context(), sandboxConfigTenantID(c), archive,
		)
	} else {
		if !strings.EqualFold(path.Ext(header.Filename), ".md") {
			_ = c.Error(apperrors.NewBadRequestError("only .md skill files are supported"))
			return
		}
		cat, err = h.catalog.RegisterCatalogFromMarkdown(
			c.Request.Context(), sandboxConfigTenantID(c), archive,
		)
	}
	if err != nil {
		respondSkillServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": catalogIDResponse(cat)})
}

func isZipArchive(data []byte) bool {
	return bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, []byte("PK\x05\x06"))
}

func (h *SkillHandler) registerCatalogFromSource(c *gin.Context) {
	var req skillSourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if stderrors.As(err, &tooLarge) {
			_ = c.Error(skillSourceRequestTooLargeError())
			return
		}
		_ = c.Error(apperrors.NewBadRequestError("invalid skill source request"))
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Instructions) == "" {
		_ = c.Error(apperrors.NewBadRequestError("name and instructions are required"))
		return
	}
	cat, err := h.catalog.RegisterCatalogFromContent(
		c.Request.Context(), sandboxConfigTenantID(c),
		req.Name, req.Description, req.Version, req.Instructions,
	)
	if err != nil {
		respondSkillServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": catalogIDResponse(cat)})
}

// DeleteCatalog godoc
// @Summary      Delete a catalog skill
// @Description  Deletes the skill definition and its stored bundle.
// @Tags         Skills
// @Param        id   path  string  true  "Catalog skill ID"
// @Success      200  {object}  map[string]interface{}
// @Router       /skills/catalog/{id} [delete]
func (h *SkillHandler) DeleteCatalog(c *gin.Context) {
	if h.catalog == nil {
		_ = c.Error(apperrors.NewInternalServerError("skill catalog is not configured"))
		return
	}
	if err := h.catalog.DeleteCatalog(
		c.Request.Context(), sandboxConfigTenantID(c), c.Param("id"),
	); err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func catalogIDResponse(cat *types.TenantSkillCatalogEntity) gin.H {
	if cat == nil {
		return gin.H{}
	}
	return gin.H{
		"id":          cat.ID,
		"name":        cat.Name,
		"version":     cat.Version,
		"description": cat.Description,
	}
}
