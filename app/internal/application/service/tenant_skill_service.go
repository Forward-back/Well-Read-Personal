package service

import (
	"context"
	"fmt"
	"time"

	"gaze/internal/application/repository"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

// TenantSkillService owns the prompt-only workspace skill catalog. Skills are
// injected into Agent sessions; no sandbox install or snapshot lifecycle exists
// in the personal edition.
type TenantSkillService struct {
	skills   repository.TenantSkillRepository
	resolver interfaces.StorageBackendResolver
	now      func() time.Time
}

// NewTenantSkillService wires the catalog repository and bundle storage.
func NewTenantSkillService(
	skillsRepo repository.TenantSkillRepository,
	resolver interfaces.StorageBackendResolver,
) *TenantSkillService {
	return &TenantSkillService{
		skills:   skillsRepo,
		resolver: resolver,
		now:      time.Now,
	}
}

func (s *TenantSkillService) fileServiceForTenant(
	ctx context.Context, tenantID uint64,
) (interfaces.FileService, error) {
	if s.resolver == nil {
		return nil, fmt.Errorf("storage resolver is not configured")
	}
	fs, _, err := s.resolver.ResolveFileService(ctx, &types.Tenant{ID: tenantID}, "", "", "")
	if err != nil {
		return nil, err
	}
	if fs == nil {
		return nil, fmt.Errorf("file service is not configured")
	}
	return fs, nil
}

func (s *TenantSkillService) deleteBundleBestEffort(ctx context.Context, tenantID uint64, ref string) {
	if ref == "" {
		return
	}
	fs, err := s.fileServiceForTenant(ctx, tenantID)
	if err != nil {
		logger.Warnf(ctx, "[skill] resolve file service to delete bundle %s failed: %v", ref, err)
		return
	}
	if err := fs.DeleteFile(ctx, ref); err != nil {
		logger.Warnf(ctx, "[skill] delete bundle %s failed: %v", ref, err)
	}
}
