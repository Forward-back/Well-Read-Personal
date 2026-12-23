package handler

import (
	"context"

	"gaze/internal/application/service"
	"gaze/internal/types"
)

// SkillHandler handles skill-related HTTP requests.
type SkillHandler struct {
	catalog skillCatalogService
	usage   skillUsageStatsService
}

type skillCatalogService interface {
	ListCatalog(ctx context.Context, tenantID uint64) ([]service.SkillCatalogView, error)
	GetCatalogDefinition(ctx context.Context, tenantID uint64, catalogID string) (*types.TenantSkillCatalogEntity, error)
	ListSelectableCatalog(ctx context.Context, tenantID uint64) ([]service.SelectableSkillView, error)
	SetCatalogEnabled(ctx context.Context, tenantID uint64, catalogID string, enabled bool) error
	UpdateCatalogDefinition(ctx context.Context, tenantID uint64, catalogID string,
		name, version, description, instructions *string) (*types.TenantSkillCatalogEntity, error)
	RegisterCatalogFromArchive(ctx context.Context, tenantID uint64, archive []byte) (*types.TenantSkillCatalogEntity, error)
	RegisterCatalogFromMarkdown(ctx context.Context, tenantID uint64, content []byte) (*types.TenantSkillCatalogEntity, error)
	RegisterCatalogFromContent(ctx context.Context, tenantID uint64, name, description, version, instructions string) (*types.TenantSkillCatalogEntity, error)
	DeleteCatalog(ctx context.Context, tenantID uint64, catalogID string) error
}

// NewSkillHandler creates a skill handler for the catalog routes.
func NewSkillHandler(catalog skillCatalogService) *SkillHandler {
	return &SkillHandler{catalog: catalog}
}

// NewSkillHandlerWithUsage also serves the Agent usage statistics panel.
func NewSkillHandlerWithUsage(
	catalog skillCatalogService,
	usage skillUsageStatsService,
) *SkillHandler {
	return &SkillHandler{catalog: catalog, usage: usage}
}
