package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "gaze/internal/errors"
	"gaze/internal/types"
)

// SkillCatalogInstallView is kept as an empty list on the catalog view for
// frontend type compatibility; prompt-only skills are never installed.
type SkillCatalogInstallView struct {
	SkillID           string    `json:"skill_id"`
	SandboxConfigID   string    `json:"sandbox_config_id"`
	SandboxConfigName string    `json:"sandbox_config_name,omitempty"`
	SandboxType       string    `json:"sandbox_type,omitempty"`
	Status            string    `json:"status"`
	Enabled           bool      `json:"enabled"`
	Error             string    `json:"error,omitempty"`
	BundleSHA256      string    `json:"bundle_sha256,omitempty"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// SkillCatalogView is one workspace skill definition.
type SkillCatalogView struct {
	ID            string                    `json:"id"`
	Name          string                    `json:"name"`
	CanEdit       bool                      `json:"can_edit"`
	Version       string                    `json:"version,omitempty"`
	Description   string                    `json:"description,omitempty"`
	BundleSHA256  string                    `json:"bundle_sha256,omitempty"`
	Enabled       bool                      `json:"enabled"`
	CreatedAt     time.Time                 `json:"created_at"`
	UpdatedAt     time.Time                 `json:"updated_at"`
	Installations []SkillCatalogInstallView `json:"installations"`
}

// SelectableSkillView is the Agent picker projection: enabled skills only, no
// instructions (the app still resolves and validates those server-side).
type SelectableSkillView struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
}

// ListSelectableCatalog returns enabled workspace skills for the Agent picker.
func (s *TenantSkillService) ListSelectableCatalog(
	ctx context.Context, tenantID uint64,
) ([]SelectableSkillView, error) {
	catalogs, err := s.skills.ListCatalogsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]SelectableSkillView, 0, len(catalogs))
	for _, cat := range catalogs {
		if cat == nil || !cat.Enabled {
			continue
		}
		out = append(out, SelectableSkillView{
			ID:          cat.ID,
			Name:        cat.Name,
			Version:     cat.Version,
			Description: cat.Description,
		})
	}
	return out, nil
}

// UpdateCatalogDefinition edits the mutable definition fields of one skill.
func (s *TenantSkillService) UpdateCatalogDefinition(
	ctx context.Context, tenantID uint64, catalogID string,
	name, version, description, instructions *string,
) (*types.TenantSkillCatalogEntity, error) {
	catalogID = strings.TrimSpace(catalogID)
	if catalogID == "" {
		return nil, apperrors.NewValidationError("缺少技能 ID")
	}
	entity, err := s.skills.GetCatalog(ctx, tenantID, catalogID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, apperrors.NewNotFoundError("技能不存在")
	}
	if name != nil {
		value := strings.TrimSpace(*name)
		if value == "" {
			return nil, apperrors.NewValidationError("技能名称不能为空")
		}
		if len([]rune(value)) > maxSkillNameRunes {
			return nil, apperrors.NewValidationError("技能名称不能超过 100 字符")
		}
		entity.Name = value
	}
	if version != nil {
		value := strings.TrimSpace(*version)
		if len([]rune(value)) > maxSkillVersionRunes {
			return nil, apperrors.NewValidationError("技能版本过长")
		}
		entity.Version = value
	}
	if description != nil {
		value := strings.TrimSpace(*description)
		if value == "" {
			return nil, apperrors.NewValidationError("技能描述不能为空")
		}
		if len([]rune(value)) > maxSkillDescriptionRunes {
			return nil, apperrors.NewValidationError("技能描述不能超过 500 字符")
		}
		entity.Description = value
	}
	if instructions != nil {
		value := strings.TrimSpace(*instructions)
		if value == "" {
			return nil, apperrors.NewValidationError("skill.md 内容不能为空")
		}
		if len([]rune(value)) > maxSkillInstructionsRunes {
			return nil, apperrors.NewValidationError("skill.md 内容超过 32000 字符")
		}
		entity.Instructions = value
	}
	if err := s.skills.UpdateCatalog(ctx, entity); err != nil {
		return nil, err
	}
	return entity, nil
}

// SetCatalogEnabled toggles whether a skill may be selected for Agent sessions.
func (s *TenantSkillService) SetCatalogEnabled(
	ctx context.Context, tenantID uint64, catalogID string, enabled bool,
) error {
	catalogID = strings.TrimSpace(catalogID)
	if catalogID == "" {
		return apperrors.NewValidationError("缺少技能 ID")
	}
	entity, err := s.skills.GetCatalog(ctx, tenantID, catalogID)
	if err != nil {
		return err
	}
	if entity == nil {
		return apperrors.NewNotFoundError("技能不存在")
	}
	entity.Enabled = enabled
	return s.skills.UpdateCatalog(ctx, entity)
}

// GetCatalogDefinition returns one workspace skill definition for editing.
func (s *TenantSkillService) GetCatalogDefinition(
	ctx context.Context, tenantID uint64, catalogID string,
) (*types.TenantSkillCatalogEntity, error) {
	catalogID = strings.TrimSpace(catalogID)
	if catalogID == "" {
		return nil, apperrors.NewValidationError("缺少技能 ID")
	}
	entity, err := s.skills.GetCatalog(ctx, tenantID, catalogID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, apperrors.NewNotFoundError("技能不存在")
	}
	return entity, nil
}

// ListCatalog returns every workspace skill definition.
func (s *TenantSkillService) ListCatalog(
	ctx context.Context, tenantID uint64,
) ([]SkillCatalogView, error) {
	catalogs, err := s.skills.ListCatalogsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]SkillCatalogView, 0, len(catalogs))
	for _, cat := range catalogs {
		if cat == nil {
			continue
		}
		out = append(out, SkillCatalogView{
			ID:            cat.ID,
			Name:          cat.Name,
			Version:       cat.Version,
			Description:   cat.Description,
			BundleSHA256:  cat.BundleSHA256,
			Enabled:       cat.Enabled,
			CreatedAt:     cat.CreatedAt,
			UpdatedAt:     cat.UpdatedAt,
			Installations: make([]SkillCatalogInstallView, 0),
		})
	}
	return out, nil
}

// RegisterCatalogFromArchive records a skill definition from a zip bundle.
// Re-uploading the same name updates the stored definition.
func (s *TenantSkillService) RegisterCatalogFromArchive(
	ctx context.Context, tenantID uint64, archive []byte,
) (*types.TenantSkillCatalogEntity, error) {
	bundle, err := ParseSkillBundle(archive)
	if err != nil {
		return nil, err
	}
	return s.upsertCatalogFromBundle(ctx, tenantID, bundle, archive)
}

// DeleteCatalog removes a definition and drops its stored zip.
func (s *TenantSkillService) DeleteCatalog(
	ctx context.Context, tenantID uint64, catalogID string,
) error {
	catalog, err := s.skills.GetCatalog(ctx, tenantID, catalogID)
	if err != nil {
		return err
	}
	if catalog == nil {
		return apperrors.NewNotFoundError("skill not found")
	}
	ref := strings.TrimSpace(catalog.BundleRef)
	if err := s.skills.DeleteCatalog(ctx, tenantID, catalogID); err != nil {
		return err
	}
	if ref != "" {
		s.deleteBundleBestEffort(ctx, tenantID, ref)
	}
	return nil
}

func (s *TenantSkillService) upsertCatalogFromBundle(
	ctx context.Context, tenantID uint64, bundle *SkillBundle, archive []byte,
) (*types.TenantSkillCatalogEntity, error) {
	existing, err := s.skills.GetCatalogByName(ctx, tenantID, bundle.Name)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if existing != nil {
		oldRef := strings.TrimSpace(existing.BundleRef)
		if err := s.storeCatalogBundle(ctx, tenantID, existing, archive); err != nil {
			return nil, err
		}
		existing.Version = bundle.Version
		existing.Description = bundle.Description
		existing.Instructions = bundle.Instructions
		existing.BundleSHA256 = bundle.SHA256
		existing.UpdatedAt = now
		if err := s.skills.UpdateCatalog(ctx, existing); err != nil {
			return nil, err
		}
		if oldRef != "" && oldRef != strings.TrimSpace(existing.BundleRef) {
			s.deleteBundleBestEffort(ctx, tenantID, oldRef)
		}
		return existing, nil
	}

	row := &types.TenantSkillCatalogEntity{
		ID: uuid.NewString(), TenantID: tenantID, Name: bundle.Name,
		Version: bundle.Version, Description: bundle.Description,
		Instructions: bundle.Instructions,
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := s.storeCatalogBundle(ctx, tenantID, row, archive); err != nil {
		return nil, err
	}
	row.BundleSHA256 = bundle.SHA256
	if err := s.skills.CreateCatalog(ctx, row); err != nil {
		if ref := strings.TrimSpace(row.BundleRef); ref != "" {
			s.deleteBundleBestEffort(ctx, tenantID, ref)
		}
		return nil, err
	}
	return row, nil
}

func (s *TenantSkillService) storeCatalogBundle(
	ctx context.Context, tenantID uint64, catalog *types.TenantSkillCatalogEntity, archive []byte,
) error {
	if catalog == nil || len(archive) == 0 {
		return nil
	}
	digest := skillArchiveSHA256(archive)
	oldRef := strings.TrimSpace(catalog.BundleRef)
	oldSHA := strings.TrimSpace(catalog.BundleSHA256)
	if oldRef != "" && oldSHA == digest {
		return nil
	}
	fs, err := s.fileServiceForTenant(ctx, tenantID)
	if err != nil {
		return err
	}
	ref, err := fs.SaveBytes(ctx, archive, tenantID,
		fmt.Sprintf("tenant-skills/catalog/%s.zip", catalog.ID), false)
	if err != nil {
		return fmt.Errorf("store catalog bundle: %w", err)
	}
	catalog.BundleRef = ref
	return nil
}

func (s *TenantSkillService) findCatalogByName(
	ctx context.Context, tenantID uint64, name string,
) (*types.TenantSkillCatalogEntity, error) {
	catalogs, err := s.skills.ListCatalogsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, cat := range catalogs {
		if cat != nil && cat.Name == name {
			return cat, nil
		}
	}
	return nil, nil
}
