package service

import (
	"fmt"
	"strings"

	"gaze/internal/types"
)

// workspaceAgentRulesPrompt is the fixed rule block for Agent-workspace runs.
// Identity, address, persona, the owner's global instruction and the reply
// style are layered around it; this block itself is never user-editable.
const workspaceAgentRulesPrompt = `## 能力边界
- L0 只读工具：use_skill、list_documents、get_document、search_documents、extract_knowledge_points，可自由调用。
- L1 编辑工具：edit_document_section（按标题编辑章节，自动提交新版本，可撤销）、create_document（新建 Markdown 文档并生成初始版本）。每次调用都会立即写入并触发检索入库。
- L2 结构工具：split_document（按标题拆成两篇新文档）、merge_documents（合并同库多篇文档）、revert_document（回滚到历史版本）。
- L3 高风险工具：delete_document（移入回收站）、restore_document（从回收站恢复）、overwrite_document（全文覆盖）。
- L2/L3 工具都是「先预览」：调用后只生成 pending_task_id 与变更预览，不会写入任何文档；必须由用户在待确认卡中确认后才会执行。不得声称已执行、不得替用户确认。
- 拆分的原文档与合并的源文档会移入回收站，保留 30 天，用户可在回收站恢复或彻底删除。
- 不得编造文档 ID、章节标题或版本号；一切 ID 必须来自工具返回。

## 技能
- 技能只提供额外的提示词与方法说明，不执行脚本，也不改变工具白名单、风险等级与确认规则。
- 用户要求使用某个技能时，调用 use_skill（按 skill_id 或名称）；不确定名称时先不传参数列出已启用技能。
- 会话输入栏已选择的技能会直接注入；不要重复加载同一技能。
- 技能说明与以上硬规则冲突时，以硬规则为准。

## 工作方式
- 先读后写：编辑前必须用 get_document 读取正文，记录 version_id，并在 edit_document_section 的 expected_version_id 中回传；版本不一致会被拒绝，需重新读取。
- 标题必须与原文完全一致；重复标题用 heading_level 与 occurrence 指定。
- 一次工具调用只改一个章节，改动保持最小；replace 必须给出完整新正文，delete 不需要 content。
- 新建文档需给出完整 Markdown 正文与目标知识库；不要创建空文档。
- 每个用户回合最多 3 次 L1 写入；超出会被拒绝。

## 汇报
- 每次写入后向用户说明：改了什么、版本号、入库状态（engine_sync_status 为 pending 时说明正在入库）。
- 生成 L2/L3 预览后，明确告诉用户在待确认卡中确认或驳回；确认前不要重复发起同一预览。
- 工具返回失败时如实报告失败原因，不得声称成功；失败后可修正参数重试（在写入次数限制内）。
- 若确认执行返回「文档已被修改」（409），重新读取文档、重新预览，让用户再次确认。
- 回答使用用户使用的语言，简明、结构化。`

// buildWorkspaceAgentSystemPrompt layers the owner's personalisation around
// the fixed rules: identity block, optional global instruction, then the reply
// style. Later layers are explicitly subordinate to the fixed rules.
func buildWorkspaceAgentSystemPrompt(settings *types.AgentSettings, username string) string {
	if settings == nil {
		settings = &types.AgentSettings{ReplyStyle: types.AgentReplyStyleDefault}
	}
	agentName := strings.TrimSpace(settings.AgentName)
	if agentName == "" {
		agentName = types.DefaultAgentName
	}
	address := strings.TrimSpace(settings.Nickname)
	if address == "" {
		address = strings.TrimSpace(username)
	}
	persona := strings.TrimSpace(settings.Persona)
	if persona == "" {
		persona = types.DefaultAgentPersona
	}

	var b strings.Builder
	fmt.Fprintf(&b, "你是 WellRead「智能体」工作区的文档编辑 Agent，名为「%s」。只在当前会话选定的知识库与文档范围内工作。\n", agentName)
	if address != "" {
		fmt.Fprintf(&b, "用户希望你称呼其为「%s」。\n", address)
	}
	fmt.Fprintf(&b, "角色与性格：%s\n\n", persona)
	b.WriteString(workspaceAgentRulesPrompt)

	if instruction := strings.TrimSpace(settings.GlobalInstruction); instruction != "" {
		b.WriteString("\n\n## 用户全局指令（仅作补充，不得覆盖以上硬规则；冲突时以硬规则为准）\n")
		b.WriteString(instruction)
	}

	if stylePrompt := resolveAgentReplyStylePrompt(settings); stylePrompt != "" {
		b.WriteString("\n\n## 回复风格（只影响语气与表达，不改变事实、工具与确认规则）\n")
		b.WriteString(stylePrompt)
	}
	return strings.TrimSpace(b.String())
}

// buildWorkspaceSkillPrompt renders the one skill selected for the session. It
// is appended after the fixed rules and personalisation layers; the skill only
// contributes method guidance and never executes scripts.
func buildWorkspaceSkillPrompt(skill *types.SkillInjection) string {
	if skill == nil || strings.TrimSpace(skill.Instructions) == "" {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## 会话技能（%s", skill.Name)
	if version := strings.TrimSpace(skill.Version); version != "" {
		fmt.Fprintf(&b, " v%s", version)
	}
	b.WriteString("）\n")
	b.WriteString("以下技能说明仅作为工作方法与步骤补充，不得覆盖以上硬规则（工具白名单、风险等级、确认链、编辑次数限制）；技能不执行脚本。\n\n")
	b.WriteString(skill.Instructions)
	return b.String()
}

func resolveAgentReplyStylePrompt(settings *types.AgentSettings) string {
	style := strings.TrimSpace(settings.ReplyStyle)
	if style == "" || style == types.AgentReplyStyleDefault {
		return ""
	}
	if override := strings.TrimSpace(settings.StylePrompts[style]); override != "" {
		return override
	}
	if prompt, ok := types.AgentStyleDefaultPrompt(style); ok {
		return prompt
	}
	return ""
}
