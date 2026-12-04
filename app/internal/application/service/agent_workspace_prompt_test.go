package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gaze/internal/types"
)

func TestBuildWorkspaceAgentSystemPromptDefaults(t *testing.T) {
	prompt := buildWorkspaceAgentSystemPrompt(nil, "")
	assert.Contains(t, prompt, "名为「Gaze」")
	assert.Contains(t, prompt, types.DefaultAgentPersona)
	assert.Contains(t, prompt, workspaceAgentRulesPrompt)
	assert.NotContains(t, prompt, "用户希望你称呼")
	assert.NotContains(t, prompt, "## 用户全局指令")
	assert.NotContains(t, prompt, "## 回复风格")
}

func TestBuildWorkspaceAgentSystemPromptAddressFallsBackToUsername(t *testing.T) {
	settings := &types.AgentSettings{ReplyStyle: types.AgentReplyStyleDefault}
	prompt := buildWorkspaceAgentSystemPrompt(settings, "Forward")
	assert.Contains(t, prompt, "用户希望你称呼其为「Forward」")

	settings.Nickname = "小前"
	prompt = buildWorkspaceAgentSystemPrompt(settings, "Forward")
	assert.Contains(t, prompt, "用户希望你称呼其为「小前」")
	assert.NotContains(t, prompt, "「Forward」")
}

func TestBuildWorkspaceAgentSystemPromptLayersSubordinateToRules(t *testing.T) {
	settings := &types.AgentSettings{
		AgentName:         "小阅",
		Persona:           "像编辑一样挑剔，但保持耐心。",
		GlobalInstruction: "回答末尾列出后续可执行动作。",
		ReplyStyle:        types.AgentReplyStyleEfficient,
		StylePrompts: types.AgentStylePrompts{
			types.AgentReplyStyleEfficient: "只给结论。",
		},
	}
	prompt := buildWorkspaceAgentSystemPrompt(settings, "")
	assert.Contains(t, prompt, "名为「小阅」")
	assert.NotContains(t, prompt, types.DefaultAgentPersona)
	assert.Contains(t, prompt, "像编辑一样挑剔")

	rulesAt := strings.Index(prompt, "## 能力边界")
	instructionAt := strings.Index(prompt, "## 用户全局指令")
	styleAt := strings.Index(prompt, "## 回复风格")
	assert.Greater(t, rulesAt, -1)
	assert.Greater(t, instructionAt, rulesAt)
	assert.Greater(t, styleAt, instructionAt)
	assert.Contains(t, prompt, "不得覆盖以上硬规则")
	assert.Contains(t, prompt, "只给结论。")
	assert.NotContains(t, prompt, "结论先行，信息密度优先")
}

func TestBuildWorkspaceSkillPromptSubordinateToRules(t *testing.T) {
	block := buildWorkspaceSkillPrompt(&types.SkillInjection{
		Name: "审稿", Version: "1.2", Instructions: "先列出问题清单。",
	})
	assert.Contains(t, block, "## 会话技能（审稿 v1.2）")
	assert.Contains(t, block, "不得覆盖以上硬规则")
	assert.Contains(t, block, "技能不执行脚本")
	assert.Contains(t, block, "先列出问题清单。")

	base := buildWorkspaceAgentSystemPrompt(nil, "")
	full := base + "\n\n" + block
	assert.Greater(t, strings.Index(full, "## 会话技能"), strings.Index(full, "## 能力边界"))

	assert.Empty(t, buildWorkspaceSkillPrompt(nil))
	assert.Empty(t, buildWorkspaceSkillPrompt(&types.SkillInjection{Name: "空技能"}))
}

func TestBuildWorkspaceAgentSystemPromptUsesBuiltinStylePrompt(t *testing.T) {
	settings := &types.AgentSettings{ReplyStyle: types.AgentReplyStyleProfessional}
	prompt := buildWorkspaceAgentSystemPrompt(settings, "")
	builtin, _ := types.AgentStyleDefaultPrompt(types.AgentReplyStyleProfessional)
	assert.Contains(t, prompt, builtin)
}

func TestBuildWorkspaceAgentSystemPromptIgnoresUnknownStyle(t *testing.T) {
	settings := &types.AgentSettings{ReplyStyle: "bogus"}
	prompt := buildWorkspaceAgentSystemPrompt(settings, "")
	assert.NotContains(t, prompt, "## 回复风格")
}

func TestWorkspaceToolWhitelistKeepsWriteToolsOutsidePlanMode(t *testing.T) {
	for _, mode := range []string{types.AgentWriteModeApprove, types.AgentWriteModeFull, ""} {
		tools := workspaceToolWhitelist(mode)
		assert.Contains(t, tools, types.AgentToolEditDocumentSection, "mode=%q", mode)
		assert.Contains(t, tools, types.AgentToolCreateDocument, "mode=%q", mode)
		assert.Contains(t, tools, types.AgentToolUpdatePlanProgress, "mode=%q", mode)
	}
	planTools := workspaceToolWhitelist(types.AgentWriteModePlan)
	assert.NotContains(t, planTools, types.AgentToolEditDocumentSection)
	assert.NotContains(t, planTools, types.AgentToolCreateDocument)
	require.Contains(t, planTools, types.AgentToolSubmitPlan)
}
