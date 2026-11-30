package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"gaze/internal/application/repository"
	"gaze/internal/types"
)

// loadSkillInjection resolves one enabled tenant catalog skill into the
// prompt payload used by ordinary QA and Agent sessions. An empty skillID
// yields nil so callers can treat "no skill" as a normal state.
func loadSkillInjection(
	ctx context.Context,
	repo repository.TenantSkillRepository,
	tenantID uint64,
	skillID string,
) (*types.SkillInjection, error) {
	skillID = strings.TrimSpace(skillID)
	if skillID == "" {
		return nil, nil
	}
	if repo == nil {
		return nil, fmt.Errorf("skill catalog is not configured")
	}
	entity, err := repo.GetCatalog(ctx, tenantID, skillID)
	if err != nil {
		return nil, err
	}
	return skillInjectionFromCatalog(entity)
}

// skillInjectionFromCatalog validates a catalog row and freezes its
// instructions plus content hash for this turn.
func skillInjectionFromCatalog(entity *types.TenantSkillCatalogEntity) (*types.SkillInjection, error) {
	if entity == nil || !entity.Enabled {
		return nil, fmt.Errorf("selected skill is unavailable")
	}
	instructions := strings.TrimSpace(entity.Instructions)
	if instructions == "" {
		return nil, fmt.Errorf("selected skill has no instructions")
	}
	if len([]rune(instructions)) > maxSkillInstructionsRunes {
		return nil, fmt.Errorf("selected skill instructions exceed the size limit")
	}
	sum := sha256.Sum256([]byte(instructions))
	return &types.SkillInjection{
		ID:           entity.ID,
		Name:         entity.Name,
		Version:      entity.Version,
		ContentHash:  hex.EncodeToString(sum[:]),
		Instructions: instructions,
	}, nil
}
