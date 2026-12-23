package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"gaze/internal/application/service"
	apperrors "gaze/internal/errors"
	"gaze/internal/middleware"
	"gaze/internal/types"
)

type fakeSkillCatalog struct {
	list        []service.SkillCatalogView
	entity      *types.TenantSkillCatalogEntity
	registerID  string
	deleteErr   error
	markdown    []byte
	contentName string
}

func (f *fakeSkillCatalog) ListCatalog(context.Context, uint64) ([]service.SkillCatalogView, error) {
	return f.list, nil
}

func (f *fakeSkillCatalog) GetCatalogDefinition(context.Context, uint64, string) (*types.TenantSkillCatalogEntity, error) {
	if f.entity == nil {
		return nil, apperrors.NewNotFoundError("技能不存在")
	}
	return f.entity, nil
}

func (f *fakeSkillCatalog) ListSelectableCatalog(context.Context, uint64) ([]service.SelectableSkillView, error) {
	return nil, nil
}

func (f *fakeSkillCatalog) SetCatalogEnabled(context.Context, uint64, string, bool) error {
	return nil
}

func (f *fakeSkillCatalog) UpdateCatalogDefinition(
	context.Context, uint64, string, *string, *string, *string, *string,
) (*types.TenantSkillCatalogEntity, error) {
	return &types.TenantSkillCatalogEntity{ID: f.registerID}, nil
}

func (f *fakeSkillCatalog) RegisterCatalogFromArchive(
	context.Context, uint64, []byte,
) (*types.TenantSkillCatalogEntity, error) {
	return &types.TenantSkillCatalogEntity{ID: f.registerID, Name: "pdf"}, nil
}

func (f *fakeSkillCatalog) RegisterCatalogFromMarkdown(
	_ context.Context, _ uint64, content []byte,
) (*types.TenantSkillCatalogEntity, error) {
	f.markdown = append([]byte(nil), content...)
	return &types.TenantSkillCatalogEntity{ID: f.registerID, Name: "md"}, nil
}

func (f *fakeSkillCatalog) RegisterCatalogFromContent(
	_ context.Context, _ uint64, name, _, _, _ string,
) (*types.TenantSkillCatalogEntity, error) {
	f.contentName = name
	return &types.TenantSkillCatalogEntity{ID: f.registerID, Name: name}, nil
}

func (f *fakeSkillCatalog) DeleteCatalog(context.Context, uint64, string) error {
	return f.deleteErr
}

func newCatalogRouter(h *SkillHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.Use(func(c *gin.Context) {
		c.Set(types.TenantIDContextKey.String(), testSkillTenantID)
		c.Next()
	})
	r.GET("/skills/catalog", h.ListCatalog)
	r.GET("/skills/catalog/:id/files/content", h.GetCatalogFile)
	r.POST("/skills/catalog", h.RegisterCatalog)
	r.DELETE("/skills/catalog/:id", h.DeleteCatalog)
	return r
}

func TestGetCatalogFileReturnsInstructions(t *testing.T) {
	catalog := &fakeSkillCatalog{entity: &types.TenantSkillCatalogEntity{
		ID: "cat-1", Name: "pdf", Instructions: "## 步骤\n\n1. 阅读\n",
	}}
	router := newCatalogRouter(NewSkillHandler(catalog))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/skills/catalog/cat-1/files/content?path=SKILL.md", nil))
	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.True(t, body.Success)
	require.Equal(t, "SKILL.md", body.Data.Path)
	require.Contains(t, body.Data.Content, "1. 阅读")
}

func TestListCatalogReturnsDefinitions(t *testing.T) {
	now := time.Now()
	catalog := &fakeSkillCatalog{list: []service.SkillCatalogView{{
		ID: "cat-1", Name: "pdf", Description: "extract", CreatedAt: now, UpdatedAt: now,
		Installations: []service.SkillCatalogInstallView{},
	}}}
	router := newCatalogRouter(NewSkillHandler(catalog))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/skills/catalog", nil))
	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Success bool `json:"success"`
		Data    []service.SkillCatalogView
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.True(t, body.Success)
	require.Len(t, body.Data, 1)
	require.Equal(t, "pdf", body.Data[0].Name)
}

func multipartSkillFile(t *testing.T, filename, content string) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = part.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return body, writer.FormDataContentType()
}

func TestRegisterCatalogAcceptsMarkdownUpload(t *testing.T) {
	catalog := &fakeSkillCatalog{registerID: "cat-md"}
	router := newCatalogRouter(NewSkillHandler(catalog))
	markdown := "---\nname: summarizer\ndescription: 总结文档\n---\n\n## 步骤\n\n1. 阅读\n"
	body, contentType := multipartSkillFile(t, "summarizer.md", markdown)
	req := httptest.NewRequest(http.MethodPost, "/skills/catalog", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	require.Equal(t, markdown, string(catalog.markdown))
}

func TestRegisterCatalogRejectsNonMarkdownUpload(t *testing.T) {
	catalog := &fakeSkillCatalog{registerID: "cat-md"}
	router := newCatalogRouter(NewSkillHandler(catalog))
	body, contentType := multipartSkillFile(t, "skill.txt", "not markdown")
	req := httptest.NewRequest(http.MethodPost, "/skills/catalog", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "only .md")
	require.Empty(t, catalog.markdown)
}

func TestRegisterCatalogCreatesSkillFromJSONContent(t *testing.T) {
	catalog := &fakeSkillCatalog{registerID: "cat-content"}
	router := newCatalogRouter(NewSkillHandler(catalog))
	body, err := json.Marshal(map[string]string{
		"name": "writer", "description": "写摘要", "version": "1.0.0", "instructions": "步骤",
	})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/skills/catalog", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	require.Equal(t, "writer", catalog.contentName)
	require.True(t, strings.Contains(w.Body.String(), "writer"))
}

func TestRegisterCatalogJSONContentRejectsOversizedBody(t *testing.T) {
	catalog := &fakeSkillCatalog{registerID: "cat-content"}
	router := newCatalogRouter(NewSkillHandler(catalog))
	req := httptest.NewRequest(http.MethodPost, "/skills/catalog",
		bytes.NewReader(oversizedSkillSourceJSON(1)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "too large")
}
