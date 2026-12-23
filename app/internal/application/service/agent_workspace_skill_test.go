package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gaze/internal/types"
)

func newSkillTestService() *agentWorkspaceService {
	repo := &installSkillRepo{catalogs: map[string]*types.TenantSkillCatalogEntity{
		"skill-1": {ID: "skill-1", TenantID: 7, Name: "审稿", Version: "1.0", Enabled: true, Instructions: "先读全文。"},
		"skill-2": {ID: "skill-2", TenantID: 7, Name: "停用", Enabled: false, Instructions: "不会加载。"},
		"skill-3": {ID: "skill-3", TenantID: 7, Name: "空", Enabled: true, Instructions: "  "},
	}}
	return &agentWorkspaceService{tenantSkills: repo}
}

func TestUseWorkspaceSkillListsEnabled(t *testing.T) {
	svc := newSkillTestService()
	result, err := svc.useWorkspaceSkill(context.Background(), 7, types.UseSkillRequest{})
	require.NoError(t, err)
	require.Equal(t, "list", result.Mode)
	require.Len(t, result.Skills, 1)
	assert.Equal(t, "审稿", result.Skills[0].Name)
}

func TestUseWorkspaceSkillLoadsByIdAndName(t *testing.T) {
	svc := newSkillTestService()
	result, err := svc.useWorkspaceSkill(context.Background(), 7, types.UseSkillRequest{SkillID: "skill-1"})
	require.NoError(t, err)
	require.Equal(t, "loaded", result.Mode)
	assert.Equal(t, "先读全文。", result.Instructions)
	assert.NotEmpty(t, result.ContentHash)

	byName, err := svc.useWorkspaceSkill(context.Background(), 7, types.UseSkillRequest{Name: "审稿"})
	require.NoError(t, err)
	require.Equal(t, "loaded", byName.Mode)
	assert.Equal(t, "skill-1", byName.Skill.ID)
}

func TestUseWorkspaceSkillRejectsDisabledEmptyAndMissing(t *testing.T) {
	svc := newSkillTestService()
	for _, id := range []string{"skill-2", "skill-3", "missing"} {
		_, err := svc.useWorkspaceSkill(context.Background(), 7, types.UseSkillRequest{SkillID: id})
		require.Error(t, err, "skill %s must fail closed", id)
	}
}

func TestValidateSessionSkill(t *testing.T) {
	svc := newSkillTestService()
	id, err := svc.validateSessionSkill(context.Background(), 7, "")
	require.NoError(t, err)
	assert.Empty(t, id)

	id, err = svc.validateSessionSkill(context.Background(), 7, " skill-1 ")
	require.NoError(t, err)
	assert.Equal(t, "skill-1", id)

	_, err = svc.validateSessionSkill(context.Background(), 7, "skill-2")
	require.Error(t, err)
}

type installSkillRepo struct {
	catalogs map[string]*types.TenantSkillCatalogEntity
}

func (r *installSkillRepo) CreateCatalog(_ context.Context, e *types.TenantSkillCatalogEntity) error {
	if r.catalogs == nil {
		r.catalogs = map[string]*types.TenantSkillCatalogEntity{}
	}
	r.catalogs[e.ID] = e
	return nil
}

func (r *installSkillRepo) GetCatalog(_ context.Context, _ uint64, id string) (*types.TenantSkillCatalogEntity, error) {
	return r.catalogs[id], nil
}

func (r *installSkillRepo) GetCatalogByName(_ context.Context, _ uint64, name string) (*types.TenantSkillCatalogEntity, error) {
	for _, c := range r.catalogs {
		if c.Name == name {
			return c, nil
		}
	}
	return nil, nil
}

func (r *installSkillRepo) ListCatalogsByTenant(_ context.Context, _ uint64) ([]*types.TenantSkillCatalogEntity, error) {
	out := make([]*types.TenantSkillCatalogEntity, 0, len(r.catalogs))
	for _, c := range r.catalogs {
		out = append(out, c)
	}
	return out, nil
}

func (r *installSkillRepo) UpdateCatalog(_ context.Context, e *types.TenantSkillCatalogEntity) error {
	r.catalogs[e.ID] = e
	return nil
}

func (r *installSkillRepo) DeleteCatalog(_ context.Context, _ uint64, id string) error {
	delete(r.catalogs, id)
	return nil
}
