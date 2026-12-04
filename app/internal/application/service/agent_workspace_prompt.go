package service

import (
	"fmt"
	"strings"

	"gaze/internal/types"
)

// workspaceAgentRulesPrompt is the fixed rule block for approve/full modes.
// Identity, address, persona, the owner's global instruction and the reply
// style are layered around it; this block itself is never user-editable.
const workspaceAgentRulesPrompt = `## 能力边界
- L0 只读工具：use_skill、list_documents、list_folders、get_document、search_documents、extract_knowledge_points，可自由调用。
- L1 编辑工具：edit_document_section（按标题编辑章节）、create_document（新建 Markdown 文档）。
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
- 新建文档需给出完整 Markdown 正文与目标知识库；目标文件夹的 folder_id 只能来自 list_folders 或 list_documents 的返回，不确定目录时先调用 list_folders；不要把目录名当 folder_id，也不要创建空文档。
- 执行已批准的计划时，每完成一步就调用 update_plan_progress 勾选对应步骤；未真正应用前不要勾选。

## 汇报
- 每次写入后向用户说明：改了什么、版本号、入库状态（engine_sync_status 为 pending 时说明正在入库）。
- 生成 L2/L3 预览后，明确告诉用户在待确认卡中确认或驳回；确认前不要重复发起同一预览。
- 工具返回失败时如实报告失败原因，不得声称成功；失败后可修正参数重试。
- 若确认执行返回「文档已被修改」（409），重新读取文档、重新预览，让用户再次确认。
- 回答使用用户使用的语言，简明、结构化。`

const workspaceApproveModeRules = `- 当前会话为「写入前确认」：edit_document_section 与 create_document 调用后只生成/更新该文档的一张待确认卡与累计行级 diff，不会立即写入；必须由用户确认后才提交版本。不得声称已修改。` +
	"\n" + `- 同一回合内对同一文档的多次编辑会合并为一张卡；同一文档已有未确认的待确认变更时，新的写入会失败，先提示用户确认或驳回。`

const workspaceFullModeRules = `- 当前会话为「完全权限」：edit_document_section 与 create_document 调用成功后立即提交版本并触发入库，可在对话卡撤销；L2/L3 仍先预览确认。`

const workspacePlanModeRules = `## 计划模式
- 当前会话为计划模式：只能调用只读工具（use_skill、list_documents、list_folders、get_document、search_documents、extract_knowledge_points）；所有写工具不可用，不要声称已修改任何文档。
- 先充分读文档，再用 submit_plan 提交执行计划。计划正文必须包含至少一个 Markdown 复选框步骤（形如 "- [ ] 步骤"），写清目标文档、章节、改动要点与验证方式；不要编造 ID、标题或版本。
- 步骤清单只用 "- [ ] " 这一种标记，界面会统一编号；步骤文本不要自带序号（如 "1."、"一、"、"P0"），需要分组时用标题分段，不要把编号混进步骤。
- 计划会在用户批准后执行；批准前不要重复提交同一计划，除非用户要求修订。
- 用户通过「提修改意见」要求修订时，重新提交完整计划（同一计划的新修订），不要只回一段说明。`

// workspaceToolWhitelist maps the effective write mode to the registered tool
// set. Only plan mode is read-only; approve and full must both keep the write
// tools (approve defers them through pending cards, full applies directly).
func workspaceToolWhitelist(writeMode string) []string {
	if types.NormalizeAgentWriteMode(writeMode) == types.AgentWriteModePlan {
		return types.AgentWorkspaceReadOnlyToolNames
	}
	return types.AgentWorkspaceToolNames
}

// buildWorkspaceAgentSystemPrompt layers the owner's personalisation around
// the fixed rules: identity block, mode rules, optional global instruction,
// then the reply style. Later layers are explicitly subordinate.
func buildWorkspaceAgentSystemPrompt(settings *types.AgentSettings, username string, modes ...string) string {
	if settings == nil {
		settings = &types.AgentSettings{ReplyStyle: types.AgentReplyStyleDefault}
	}
	writeMode := types.AgentWriteModeApprove
	if len(modes) > 0 {
		writeMode = types.NormalizeAgentWriteMode(modes[0])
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
	if writeMode == types.AgentWriteModePlan {
		b.WriteString(workspacePlanModeRules)
	} else {
		b.WriteString(workspaceAgentRulesPrompt)
		if writeMode == types.AgentWriteModeFull {
			b.WriteString("\n\n" + workspaceFullModeRules)
		} else {
			b.WriteString("\n\n" + workspaceApproveModeRules)
		}
	}
	// Mode-specific write rules replace the L1 wording; L2/L3 remain the same.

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

// buildPlanExecutionPrompt injects an approved plan as hidden execution
// context. The plan body is not shown as a chat message.
func buildPlanExecutionPrompt(plan *types.AgentPlanView) string {
	if plan == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 已批准的执行计划\n")
	fmt.Fprintf(&b, "计划《%s》（%s）。按下列步骤执行；每完成一步调用 update_plan_progress 勾选对应 step_index；实际写入工具在可用时传入 plan_step_index，便于待确认卡与步骤联动。用户可能随时停止并修正，下一回合从剩余未完成步骤继续。\n\n", plan.Title, plan.ID)
	b.WriteString(plan.Content)
	return b.String()
}

// buildDraftMergePrompt instructs the Agent to merge the owner's stale draft
// with the latest document in one overwrite, so the pending card can resolve
// the draft only after the version is applied.
func buildDraftMergePrompt(knowledgeID string) string {
	return fmt.Sprintf(`## 草稿合并任务
用户要求把文档 %s 的草稿与最新版合并。先读取最新版与草稿内容（草稿内容已随本回合提供），生成一份完整合并稿，并调用 overwrite_document 一次性提交；不要在章节级反复编辑。合并结果会进入 L3 确认卡，确认成功后才删除草稿；驳回、失败或过期时保留草稿。`, knowledgeID)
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
