package service

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gaze/internal/types"
)

func TestSkillInjectionFromCatalogFreezesInstructions(t *testing.T) {
	injection, err := skillInjectionFromCatalog(&types.TenantSkillCatalogEntity{
		ID: "skill-1", Name: "审稿", Version: "1.0", Enabled: true,
		Instructions: "  先读全文。  ",
	})
	require.NoError(t, err)
	require.NotNil(t, injection)
	assert.Equal(t, "先读全文。", injection.Instructions)
	sum := sha256.Sum256([]byte("先读全文。"))
	assert.Equal(t, hex.EncodeToString(sum[:]), injection.ContentHash)
}

func TestSkillInjectionFromCatalogFailsClosed(t *testing.T) {
	_, err := skillInjectionFromCatalog(nil)
	require.Error(t, err)

	_, err = skillInjectionFromCatalog(&types.TenantSkillCatalogEntity{
		ID: "skill-1", Name: "停用", Enabled: false,
	})
	require.Error(t, err)

	_, err = skillInjectionFromCatalog(&types.TenantSkillCatalogEntity{
		ID: "skill-2", Name: "空", Enabled: true,
	})
	require.Error(t, err)

	_, err = skillInjectionFromCatalog(&types.TenantSkillCatalogEntity{
		ID: "skill-3", Name: "超长", Enabled: true,
		Instructions: strings.Repeat("字", maxSkillInstructionsRunes+1),
	})
	require.Error(t, err)
}
