package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gaze/internal/types"
)

// WorkspaceToolBackend executes Agent-workspace document operations. Scope and
// turn are supplied by the caller; tool arguments never widen them.
type WorkspaceToolBackend interface {
	ListWorkspaceDocuments(ctx context.Context, req types.ListDocumentsRequest) (*types.WorkspaceDocumentList, error)
	ListWorkspaceFolders(ctx context.Context, req types.ListFoldersRequest) (*types.WorkspaceFolderList, error)
	GetWorkspaceDocument(ctx context.Context, req types.GetDocumentRequest) (*types.WorkspaceDocumentContentResult, error)
	SearchWorkspaceDocuments(ctx context.Context, req types.SearchDocumentsRequest) (*types.WorkspaceSearchResult, error)
	ExtractWorkspaceKnowledgePoints(ctx context.Context, req types.ExtractKnowledgePointsRequest) (*types.WorkspaceKnowledgePoints, error)
	EditWorkspaceDocumentSection(ctx context.Context, req types.AgentDocumentEditRequest) (*types.AgentDocumentEditResult, error)
	CreateWorkspaceDocument(ctx context.Context, req types.AgentDocumentCreateRequest) (*types.AgentDocumentCreateResult, error)
	// UseWorkspaceSkill lists enabled workspace skills or loads one skill's
	// instructions. Read-only; scripts are never executed.
	UseWorkspaceSkill(ctx context.Context, req types.UseSkillRequest) (*types.UseSkillResult, error)
	// CreateWorkspacePending stores a dry-run L2/L3 plan and returns its pending
	// task; nothing is written to documents until the owner confirms.
	CreateWorkspacePending(ctx context.Context, req *types.AgentPendingPlanRequest) (*types.AgentPendingTask, error)
	// WorkspaceWriteMode returns the write mode snapshotted for this turn.
	WorkspaceWriteMode() string
	// PlanWorkspaceEdit/PlanWorkspaceCreate turn L1 writes into pending cards
	// in approve mode, bound to this turn's scope.
	PlanWorkspaceEdit(ctx context.Context, req *types.AgentDocumentEditRequest) (*types.AgentPendingTask, error)
	PlanWorkspaceCreate(ctx context.Context, req *types.AgentDocumentCreateRequest) (*types.AgentPendingTask, error)
	// SubmitWorkspacePlan persists a plan-mode execution plan.
	SubmitWorkspacePlan(ctx context.Context, req *types.SubmitPlanRequest) (*types.AgentPlanView, error)
	// UpdateWorkspacePlanProgress ticks one plan step while executing.
	UpdateWorkspacePlanProgress(ctx context.Context, req *types.UpdatePlanProgressRequest) (*types.AgentPlanView, error)
}

// WorkspaceTools is the registry-facing bundle of workspace tools.
type WorkspaceTools struct {
	UseSkill               *UseSkillTool
	ListDocuments          *ListDocumentsTool
	ListFolders            *ListFoldersTool
	GetDocument            *GetDocumentTool
	SearchDocuments        *SearchDocumentsTool
	ExtractKnowledgePoints *ExtractKnowledgePointsTool
	EditDocumentSection    *EditDocumentSectionTool
	CreateDocument         *CreateDocumentTool
	SplitDocument          *SplitDocumentTool
	MergeDocuments         *MergeDocumentsTool
	DeleteDocument         *DeleteDocumentTool
	RestoreDocument        *RestoreDocumentTool
	OverwriteDocument      *OverwriteDocumentTool
	RevertDocument         *RevertDocumentTool
	SubmitPlan             *SubmitPlanTool
	UpdatePlanProgress     *UpdatePlanProgressTool
	scope                  types.AgentWorkspaceScope
	turn                   *types.AgentWorkspaceTurnContext
}

// NewWorkspaceTools builds the workspace tools bound to one backend and scope.
func NewWorkspaceTools(
	backend WorkspaceToolBackend,
	scope types.AgentWorkspaceScope,
	turn *types.AgentWorkspaceTurnContext,
) *WorkspaceTools {
	return &WorkspaceTools{
		UseSkill:               &UseSkillTool{BaseTool: newUseSkillBase(), backend: backend},
		ListDocuments:          &ListDocumentsTool{BaseTool: newListDocumentsBase(), backend: backend},
		ListFolders:            &ListFoldersTool{BaseTool: newListFoldersBase(), backend: backend},
		GetDocument:            &GetDocumentTool{BaseTool: newGetDocumentBase(), backend: backend},
		SearchDocuments:        &SearchDocumentsTool{BaseTool: newSearchDocumentsBase(), backend: backend},
		ExtractKnowledgePoints: &ExtractKnowledgePointsTool{BaseTool: newExtractKnowledgePointsBase(), backend: backend},
		EditDocumentSection:    &EditDocumentSectionTool{BaseTool: newEditDocumentSectionBase(), backend: backend},
		CreateDocument:         &CreateDocumentTool{BaseTool: newCreateDocumentBase(), backend: backend},
		SplitDocument:          &SplitDocumentTool{BaseTool: newSplitDocumentBase(), backend: backend, bundleScope: scope, bundleTurn: turn},
		MergeDocuments:         &MergeDocumentsTool{BaseTool: newMergeDocumentsBase(), backend: backend, bundleScope: scope, bundleTurn: turn},
		DeleteDocument:         &DeleteDocumentTool{BaseTool: newDeleteDocumentBase(), backend: backend, bundleScope: scope, bundleTurn: turn},
		RestoreDocument:        &RestoreDocumentTool{BaseTool: newRestoreDocumentBase(), backend: backend, bundleScope: scope, bundleTurn: turn},
		OverwriteDocument:      &OverwriteDocumentTool{BaseTool: newOverwriteDocumentBase(), backend: backend, bundleScope: scope, bundleTurn: turn},
		RevertDocument:         &RevertDocumentTool{BaseTool: newRevertDocumentBase(), backend: backend, bundleScope: scope, bundleTurn: turn},
		SubmitPlan:             &SubmitPlanTool{BaseTool: newSubmitPlanBase(), backend: backend, bundleScope: scope, bundleTurn: turn},
		UpdatePlanProgress:     &UpdatePlanProgressTool{BaseTool: newUpdatePlanProgressBase(), backend: backend, bundleTurn: turn},
		scope:                  scope,
		turn:                   turn,
	}
}

// RegisterWorkspaceTools registers workspace tools. A nil allowed slice
// exposes every tool; a non-nil empty slice exposes none, so callers that
// compute a dynamic allowlist cannot accidentally fail open.
func RegisterWorkspaceTools(registry *ToolRegistry, bundle *WorkspaceTools, allowed ...string) {
	allow := make(map[string]bool, len(allowed))
	for _, name := range allowed {
		allow[name] = true
	}
	register := func(tool types.Tool) {
		if allowed != nil && !allow[tool.Name()] {
			return
		}
		registry.RegisterTool(tool)
	}
	register(bundle.UseSkill)
	register(bundle.ListDocuments)
	register(bundle.ListFolders)
	register(bundle.GetDocument)
	register(bundle.SearchDocuments)
	register(bundle.ExtractKnowledgePoints)
	register(bundle.EditDocumentSection)
	register(bundle.CreateDocument)
	register(bundle.SplitDocument)
	register(bundle.MergeDocuments)
	register(bundle.DeleteDocument)
	register(bundle.RestoreDocument)
	register(bundle.OverwriteDocument)
	register(bundle.RevertDocument)
	register(bundle.SubmitPlan)
	register(bundle.UpdatePlanProgress)
}

func failedToolResult(err error) *types.ToolResult {
	return &types.ToolResult{Success: false, Error: err.Error(), Output: "工具调用失败：" + err.Error()}
}

// ---- use_skill ------------------------------------------------------------

type UseSkillTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newUseSkillBase() BaseTool {
	return NewBaseTool(types.AgentToolUseSkill,
		"加载本工作区已启用技能的提示词与方法说明。传入 skill_id 或 name 加载指定技能；都不传则列出已启用技能。只读，不执行任何脚本。",
		json.RawMessage(`{
			"type":"object",
			"properties":{
				"skill_id":{"type":"string","description":"技能 ID，优先于 name"},
				"name":{"type":"string","description":"技能名称（不区分大小写）"}
			}
		}`))
}

func (t *UseSkillTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.UseSkillRequest
	if len(args) > 0 {
		if err := json.Unmarshal(args, &req); err != nil {
			return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
		}
	}
	result, err := t.backend.UseWorkspaceSkill(ctx, req)
	if err != nil {
		return failedToolResult(err), nil
	}
	if result.Mode == "list" {
		lines := make([]string, 0, len(result.Skills))
		for _, skill := range result.Skills {
			line := fmt.Sprintf("- %s（id=%s）", skill.Name, skill.ID)
			if skill.Description != "" {
				line += "：" + skill.Description
			}
			lines = append(lines, line)
		}
		output := fmt.Sprintf("共 %d 个已启用技能", len(result.Skills))
		if len(lines) > 0 {
			output += "：\n" + joinLines(lines)
		}
		return &types.ToolResult{
			Success: true,
			Output:  output,
			Data:    map[string]interface{}{"mode": "list", "skills": result.Skills},
		}, nil
	}
	return &types.ToolResult{
		Success: true,
		Output: fmt.Sprintf("已加载技能「%s」，按下列说明工作（不执行脚本）：\n\n%s",
			result.Skill.Name, result.Instructions),
		Data: map[string]interface{}{
			"mode":         "loaded",
			"skill":        result.Skill,
			"content_hash": result.ContentHash,
			"instructions": result.Instructions,
		},
	}, nil
}

// ---- list_documents -------------------------------------------------------

type ListDocumentsTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newListDocumentsBase() BaseTool {
	return NewBaseTool(types.AgentToolListDocuments,
		"列出当前会话范围内的知识库 Markdown 文档，可按文件夹或关键字过滤。",
		json.RawMessage(`{
			"type":"object",
			"properties":{
				"knowledge_base_id":{"type":"string","description":"限定知识库 ID，缺省列出会话全部知识库"},
				"folder_id":{"type":"string","description":"限定文件夹 ID"},
				"keyword":{"type":"string","description":"按标题/文件名关键字过滤"},
				"limit":{"type":"integer","minimum":1,"maximum":50,"description":"最多返回条数，默认 30"}
			}
		}`))
}

func (t *ListDocumentsTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.ListDocumentsRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	result, err := t.backend.ListWorkspaceDocuments(ctx, req)
	if err != nil {
		return failedToolResult(err), nil
	}
	lines := make([]string, 0, len(result.Documents))
	for _, doc := range result.Documents {
		line := fmt.Sprintf("- %s（id=%s，状态=%s）", doc.Title, doc.ID, doc.ParseStatus)
		lines = append(lines, line)
	}
	output := fmt.Sprintf("共 %d 篇文档", result.Count)
	if len(lines) > 0 {
		output += "：\n" + joinLines(lines)
	}
	return &types.ToolResult{
		Success: true,
		Output:  output,
		Data:    map[string]interface{}{"documents": result.Documents, "count": result.Count},
	}, nil
}

// ---- list_folders ---------------------------------------------------------

type ListFoldersTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newListFoldersBase() BaseTool {
	return NewBaseTool(types.AgentToolListFolders,
		"列出会话范围内知识库的文件夹（folder_id、路径、文档数）。新建文档前用它确定目标 folder_id；folder_id 只能来自工具返回。",
		json.RawMessage(`{
			"type":"object",
			"properties":{
				"knowledge_base_id":{"type":"string","description":"限定知识库 ID，缺省列出会话全部知识库"}
			}
		}`))
}

func (t *ListFoldersTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.ListFoldersRequest
	if len(args) > 0 {
		if err := json.Unmarshal(args, &req); err != nil {
			return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
		}
	}
	result, err := t.backend.ListWorkspaceFolders(ctx, req)
	if err != nil {
		return failedToolResult(err), nil
	}
	lines := make([]string, 0, len(result.Folders))
	for _, folder := range result.Folders {
		line := fmt.Sprintf("- 《%s》/%s（folder_id=%s，文档 %d 篇）",
			folder.KnowledgeBaseName, folder.Path, folder.FolderID, folder.DocumentCount)
		lines = append(lines, line)
	}
	output := fmt.Sprintf("共 %d 个文件夹", result.Count)
	if len(lines) > 0 {
		output += "：\n" + joinLines(lines)
	}
	return &types.ToolResult{
		Success: true,
		Output:  output,
		Data:    map[string]interface{}{"folders": result.Folders, "count": result.Count},
	}, nil
}

// ---- get_document ---------------------------------------------------------

type GetDocumentTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newGetDocumentBase() BaseTool {
	return NewBaseTool(types.AgentToolGetDocument,
		"读取指定文档的当前 Markdown 正文、版本与入库状态；编辑前必须先读。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_id"],
			"properties":{
				"knowledge_id":{"type":"string","description":"文档（knowledge）ID"},
				"max_chars":{"type":"integer","minimum":1000,"maximum":60000,"description":"返回字符上限，默认 30000"}
			}
		}`))
}

func (t *GetDocumentTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.GetDocumentRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	result, err := t.backend.GetWorkspaceDocument(ctx, req)
	if err != nil {
		return failedToolResult(err), nil
	}
	header := fmt.Sprintf("文档《%s》（id=%s，版本=%s，入库=%s，字符数=%d）",
		result.Title, result.DocumentID, result.VersionLabel, result.EngineSyncStatus, result.CharCount)
	return &types.ToolResult{
		Success: true,
		Output:  header + "\n\n" + result.Markdown,
		Data: map[string]interface{}{
			"document_id":        result.DocumentID,
			"title":              result.Title,
			"version_id":         result.VersionID,
			"version_label":      result.VersionLabel,
			"engine_sync_status": result.EngineSyncStatus,
			"chunk_count":        result.ChunkCount,
			"char_count":         result.CharCount,
			"truncated":          result.Truncated,
			"versions":           result.Versions,
		},
	}, nil
}

// ---- search_documents -----------------------------------------------------

type SearchDocumentsTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newSearchDocumentsBase() BaseTool {
	return NewBaseTool(types.AgentToolSearchDocuments,
		"在会话范围内的知识库中检索与问题相关的原文片段（返回 chunk 摘要）。",
		json.RawMessage(`{
			"type":"object",
			"required":["query"],
			"properties":{
				"query":{"type":"string","description":"检索问题或关键词"},
				"knowledge_base_ids":{"type":"array","items":{"type":"string"},"description":"限定知识库，缺省用会话范围"},
				"document_ids":{"type":"array","items":{"type":"string"},"description":"限定文档，缺省用会话范围"},
				"limit":{"type":"integer","minimum":1,"maximum":20,"description":"返回条数，默认 8"}
			}
		}`))
}

func (t *SearchDocumentsTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.SearchDocumentsRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	result, err := t.backend.SearchWorkspaceDocuments(ctx, req)
	if err != nil {
		return failedToolResult(err), nil
	}
	lines := make([]string, 0, len(result.Results))
	for i, hit := range result.Results {
		lines = append(lines, fmt.Sprintf("%d. 《%s》(%s) 片段 %d：%s",
			i+1, hit.DocumentTitle, hit.DocumentID, hit.ChunkIndex, hit.Excerpt))
	}
	output := fmt.Sprintf("命中 %d 条", result.Count)
	if len(lines) > 0 {
		output += "：\n" + joinLines(lines)
	}
	return &types.ToolResult{
		Success: true,
		Output:  output,
		Data:    map[string]interface{}{"results": result.Results, "count": result.Count, "search_source": result.SearchSource},
	}, nil
}

// ---- extract_knowledge_points --------------------------------------------

type ExtractKnowledgePointsTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newExtractKnowledgePointsBase() BaseTool {
	return NewBaseTool(types.AgentToolExtractKnowledgePoints,
		"读取指定文档并提炼知识点清单（只读，不写库）。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_id"],
			"properties":{
				"knowledge_id":{"type":"string","description":"文档 ID"},
				"focus":{"type":"string","description":"提炼侧重点，可选"},
				"max_points":{"type":"integer","minimum":1,"maximum":20,"description":"最多要点数，默认 8"}
			}
		}`))
}

func (t *ExtractKnowledgePointsTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.ExtractKnowledgePointsRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	result, err := t.backend.ExtractWorkspaceKnowledgePoints(ctx, req)
	if err != nil {
		return failedToolResult(err), nil
	}
	lines := make([]string, 0, len(result.Points))
	for i, point := range result.Points {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, point))
	}
	return &types.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("《%s》知识点：\n%s", result.Title, joinLines(lines)),
		Data:    map[string]interface{}{"document_id": result.DocumentID, "title": result.Title, "points": result.Points},
	}, nil
}

// ---- edit_document_section ------------------------------------------------

type EditDocumentSectionTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newEditDocumentSectionBase() BaseTool {
	return NewBaseTool(types.AgentToolEditDocumentSection,
		"按标题定位章节并编辑文档（L1：自动提交新版本，可撤销）。"+
			"action 支持 replace/append/prepend/delete；标题必须与原文完全一致，重复标题用 heading_level 与 occurrence 区分。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_id","heading","action"],
			"properties":{
				"knowledge_id":{"type":"string","description":"文档 ID"},
				"heading":{"type":"string","description":"目标章节标题（不含 #）"},
				"heading_level":{"type":"integer","minimum":1,"maximum":6,"description":"标题层级，用于消歧"},
				"occurrence":{"type":"integer","minimum":1,"description":"同名标题第几处，默认 1"},
				"action":{"type":"string","enum":["replace","append","prepend","delete"],"description":"编辑动作"},
				"content":{"type":"string","description":"新正文（delete 时省略）"},
				"expected_version_id":{"type":"string","description":"读取时的版本 ID；不一致会拒绝编辑"},
				"tool_summary":{"type":"string","description":"一句变更说明，写入版本记录"},
				"plan_step_index":{"type":"integer","minimum":0,"description":"执行已批准计划时对应的步骤序号"}
			}
		}`))
}

func (t *EditDocumentSectionTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.EditDocumentSectionArgs
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	if t.backend.WorkspaceWriteMode() == types.AgentWriteModeApprove {
		task, err := t.backend.PlanWorkspaceEdit(ctx, &types.AgentDocumentEditRequest{
			KnowledgeID:       req.KnowledgeID,
			Heading:           req.Heading,
			HeadingLevel:      req.HeadingLevel,
			Occurrence:        req.Occurrence,
			Action:            req.Action,
			Content:           req.Content,
			ExpectedVersionID: req.ExpectedVersionID,
			Summary:           req.ToolSummary,
			PlanStepIndex:     req.PlanStepIndex,
		})
		if err != nil {
			return failedToolResult(err), nil
		}
		return pendingToolResult(task), nil
	}
	result, err := t.backend.EditWorkspaceDocumentSection(ctx, types.AgentDocumentEditRequest{
		KnowledgeID:       req.KnowledgeID,
		Heading:           req.Heading,
		HeadingLevel:      req.HeadingLevel,
		Occurrence:        req.Occurrence,
		Action:            req.Action,
		Content:           req.Content,
		ExpectedVersionID: req.ExpectedVersionID,
		Summary:           req.ToolSummary,
	})
	if err != nil {
		return failedToolResult(err), nil
	}
	output := fmt.Sprintf("已提交 %s：章节「%s」，版本 %s（+%d/-%d 行），入库状态 %s。",
		result.Action, result.SectionHeading, result.VersionLabel,
		result.ChangedLinesAdded, result.ChangedLinesRemoved, result.EngineSyncStatus)
	return &types.ToolResult{
		Success: true,
		Output:  output,
		Data: map[string]interface{}{
			"document_id":            result.DocumentID,
			"title":                  result.Title,
			"section_heading":        result.SectionHeading,
			"action":                 result.Action,
			"version_id":             result.VersionID,
			"version_label":          result.VersionLabel,
			"previous_version_id":    result.PreviousVersionID,
			"previous_version_label": result.PreviousVersionLabel,
			"changed_lines_added":    result.ChangedLinesAdded,
			"changed_lines_removed":  result.ChangedLinesRemoved,
			"engine_sync_status":     result.EngineSyncStatus,
		},
	}, nil
}

// ---- create_document ------------------------------------------------------

type CreateDocumentTool struct {
	BaseTool
	backend WorkspaceToolBackend
}

func newCreateDocumentBase() BaseTool {
	return NewBaseTool(types.AgentToolCreateDocument,
		"在会话范围内的知识库中新建 Markdown 文档（L1：自动提交初始版本，可撤销）。不确定目标目录时先调用 list_folders 获取 folder_id。",
		json.RawMessage(`{
			"type":"object",
			"required":["title","content"],
			"properties":{
				"knowledge_base_id":{"type":"string","description":"目标知识库；缺省用会话第一个知识库"},
				"folder_id":{"type":"string","description":"目标文件夹 ID，必须来自 list_folders 或 list_documents 的返回；缺省根目录"},
				"title":{"type":"string","description":"文档标题"},
				"content":{"type":"string","description":"完整 Markdown 正文"},
				"plan_step_index":{"type":"integer","minimum":0,"description":"执行已批准计划时对应的步骤序号"}
			}
		}`))
}

func (t *CreateDocumentTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.CreateDocumentArgs
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	if t.backend.WorkspaceWriteMode() == types.AgentWriteModeApprove {
		task, err := t.backend.PlanWorkspaceCreate(ctx, &types.AgentDocumentCreateRequest{
			KnowledgeBaseID: req.KnowledgeBaseID,
			FolderID:        req.FolderID,
			Title:           req.Title,
			Content:         req.Content,
			PlanStepIndex:   req.PlanStepIndex,
		})
		if err != nil {
			return failedToolResult(err), nil
		}
		return pendingToolResult(task), nil
	}
	result, err := t.backend.CreateWorkspaceDocument(ctx, types.AgentDocumentCreateRequest{
		KnowledgeBaseID: req.KnowledgeBaseID,
		FolderID:        req.FolderID,
		Title:           req.Title,
		Content:         req.Content,
	})
	if err != nil {
		return failedToolResult(err), nil
	}
	output := fmt.Sprintf("已新建文档《%s》（id=%s），版本 %s，入库状态 %s。",
		result.Title, result.DocumentID, result.VersionLabel, result.EngineSyncStatus)
	return &types.ToolResult{
		Success: true,
		Output:  output,
		Data: map[string]interface{}{
			"document_id":        result.DocumentID,
			"title":              result.Title,
			"knowledge_base_id":  result.KnowledgeBaseID,
			"folder_id":          result.FolderID,
			"version_id":         result.VersionID,
			"version_label":      result.VersionLabel,
			"engine_sync_status": result.EngineSyncStatus,
		},
	}, nil
}

// ---- plan mode ------------------------------------------------------------

type SubmitPlanTool struct {
	BaseTool
	backend     WorkspaceToolBackend
	bundleScope types.AgentWorkspaceScope
	bundleTurn  *types.AgentWorkspaceTurnContext
}

func newSubmitPlanBase() BaseTool {
	return NewBaseTool(types.AgentToolSubmitPlan,
		"提交一份可编辑的执行计划。计划正文必须包含至少一个 \"- [ ] 步骤\" 复选框；不写入任何知识库文档。",
		json.RawMessage(`{
			"type":"object",
			"required":["content"],
			"properties":{
				"title":{"type":"string","description":"计划标题"},
				"content":{"type":"string","description":"完整计划 Markdown，必须含 - [ ] 步骤"}
			}
		}`))
}

func (t *SubmitPlanTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.SubmitPlanRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	view, err := t.backend.SubmitWorkspacePlan(ctx, &req)
	if err != nil {
		return failedToolResult(err), nil
	}
	output := fmt.Sprintf("已提交执行计划《%s》（%d 个步骤，v%d）。计划正文不写入知识库，等待用户批准。",
		view.Title, len(view.Steps), view.Revision)
	return &types.ToolResult{
		Success: true, Output: output,
		Data: map[string]interface{}{
			"plan_id": view.ID, "title": view.Title, "status": view.Status,
			"revision": view.Revision, "steps": view.Steps, "read_only": view.ReadOnly,
		},
	}, nil
}

type UpdatePlanProgressTool struct {
	BaseTool
	backend    WorkspaceToolBackend
	bundleTurn *types.AgentWorkspaceTurnContext
}

func newUpdatePlanProgressBase() BaseTool {
	return NewBaseTool(types.AgentToolUpdatePlanProgress,
		"执行已批准计划时勾选一个步骤。只更新计划文档复选框与进度，不修改知识库文档。",
		json.RawMessage(`{
			"type":"object",
			"required":["step_index"],
			"properties":{
				"step_index":{"type":"integer","minimum":0,"description":"从 0 开始的步骤序号"},
				"status":{"type":"string","enum":["pending","in_progress","waiting_confirm","done","blocked"],"description":"默认 done"}
			}
		}`))
}

func (t *UpdatePlanProgressTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var req types.UpdatePlanProgressRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	if t.bundleTurn == nil || strings.TrimSpace(t.bundleTurn.PlanID) == "" {
		return failedToolResult(fmt.Errorf("当前回合没有执行中的计划")), nil
	}
	view, err := t.backend.UpdateWorkspacePlanProgress(ctx, &req)
	if err != nil {
		return failedToolResult(err), nil
	}
	if strings.TrimSpace(req.Status) == "" {
		req.Status = types.AgentPlanStepDone
	}
	return &types.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("计划《%s》更新步骤 %d：%s。", view.Title, req.StepIndex+1, req.Status),
		Data: map[string]interface{}{
			"plan_id": view.ID, "status": view.Status, "steps": view.Steps,
		},
	}, nil
}

func joinLines(lines []string) string {
	out := ""
	for i, line := range lines {
		if i > 0 {
			out += "\n"
		}
		out += line
	}
	return out
}

// ---- L2/L3 dry-run tools --------------------------------------------------

func pendingToolResult(task *types.AgentPendingTask) *types.ToolResult {
	diff := ""
	var wrapper map[string]interface{}
	if err := json.Unmarshal(task.DryRun, &wrapper); err == nil {
		if value, ok := wrapper["diff"].(string); ok {
			diff = value
		}
	}
	data := map[string]interface{}{
		"pending_task_id": task.ID,
		"risk_level":      task.RiskLevel,
		"tool_name":       task.ToolName,
		"status":          task.Status,
		"expires_at":      task.ExpiresAt.Format(time.RFC3339),
		"diff":            diff,
		"dry_run":         wrapper,
	}
	output := fmt.Sprintf("%s（%s）已生成预览：%s 请在待确认卡中确认或驳回，确认前不会写入任何文档。", task.ToolName, task.RiskLevel, diff)
	return &types.ToolResult{Success: true, Output: output, Data: data}
}

func submitPending(
	ctx context.Context,
	backend WorkspaceToolBackend,
	scope types.AgentWorkspaceScope,
	turn *types.AgentWorkspaceTurnContext,
	toolName, riskLevel string,
	fill func(*types.AgentPendingPlanRequest),
) (*types.ToolResult, error) {
	req := &types.AgentPendingPlanRequest{ToolName: toolName, RiskLevel: riskLevel, Scope: scope}
	if turn != nil {
		req.Turn = *turn
	}
	fill(req)
	task, err := backend.CreateWorkspacePending(ctx, req)
	if err != nil {
		return failedToolResult(err), nil
	}
	return pendingToolResult(task), nil
}

type SplitDocumentTool struct {
	BaseTool
	backend     WorkspaceToolBackend
	bundleScope types.AgentWorkspaceScope
	bundleTurn  *types.AgentWorkspaceTurnContext
}

func newSplitDocumentBase() BaseTool {
	return NewBaseTool(types.AgentToolSplitDocument,
		"按标题把文档拆成两篇新文档，原文档移入回收站（30 天内可恢复）。L2：先返回预览与 pending_task_id，用户确认后才执行。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_id","heading","new_title"],
			"properties":{
				"knowledge_id":{"type":"string"},
				"heading":{"type":"string","description":"从哪个标题开始拆出（含该章节及其子章节）"},
				"heading_level":{"type":"integer","minimum":1,"maximum":6},
				"new_title":{"type":"string","description":"拆出的新文档标题"},
				"expected_version_id":{"type":"string","description":"读取时的版本 ID，用于冲突检测"},
				"tool_summary":{"type":"string"}
			}
		}`))
}

func (t *SplitDocumentTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var payload types.SplitDocumentArgs
	if err := json.Unmarshal(args, &payload); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	return submitPending(ctx, t.backend, t.bundleScope, t.bundleTurn,
		types.AgentToolSplitDocument, types.AgentRiskL2, func(req *types.AgentPendingPlanRequest) {
			req.Split = &payload
		})
}

type MergeDocumentsTool struct {
	BaseTool
	backend     WorkspaceToolBackend
	bundleScope types.AgentWorkspaceScope
	bundleTurn  *types.AgentWorkspaceTurnContext
}

func newMergeDocumentsBase() BaseTool {
	return NewBaseTool(types.AgentToolMergeDocuments,
		"把同一知识库内的多篇文档合并为一篇新文档，源文档移入回收站（30 天内可恢复）。L2：先返回预览与 pending_task_id，用户确认后才执行。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_ids"],
			"properties":{
				"knowledge_ids":{"type":"array","items":{"type":"string"},"minItems":2},
				"title":{"type":"string","description":"合并后的文档标题，缺省用第一篇标题（合并）"},
				"expected_version_id":{"type":"string"},
				"tool_summary":{"type":"string"}
			}
		}`))
}

func (t *MergeDocumentsTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var payload types.MergeDocumentsArgs
	if err := json.Unmarshal(args, &payload); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	return submitPending(ctx, t.backend, t.bundleScope, t.bundleTurn,
		types.AgentToolMergeDocuments, types.AgentRiskL2, func(req *types.AgentPendingPlanRequest) {
			req.Merge = &payload
		})
}

type DeleteDocumentTool struct {
	BaseTool
	backend     WorkspaceToolBackend
	bundleScope types.AgentWorkspaceScope
	bundleTurn  *types.AgentWorkspaceTurnContext
}

func newDeleteDocumentBase() BaseTool {
	return NewBaseTool(types.AgentToolDeleteDocument,
		"把文档移入回收站（30 天内可在回收站恢复或彻底删除）。L3：先返回预览与 pending_task_id，用户二次确认后才执行。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_ids"],
			"properties":{
				"knowledge_ids":{"type":"array","items":{"type":"string"},"minItems":1},
				"tool_summary":{"type":"string"}
			}
		}`))
}

func (t *DeleteDocumentTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var payload types.DeleteDocumentsArgs
	if err := json.Unmarshal(args, &payload); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	return submitPending(ctx, t.backend, t.bundleScope, t.bundleTurn,
		types.AgentToolDeleteDocument, types.AgentRiskL3, func(req *types.AgentPendingPlanRequest) {
			req.Delete = &payload
		})
}

type RestoreDocumentTool struct {
	BaseTool
	backend     WorkspaceToolBackend
	bundleScope types.AgentWorkspaceScope
	bundleTurn  *types.AgentWorkspaceTurnContext
}

func newRestoreDocumentBase() BaseTool {
	return NewBaseTool(types.AgentToolRestoreDocument,
		"从回收站恢复文档。L3：先返回预览与 pending_task_id，用户二次确认后才执行。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_ids"],
			"properties":{
				"knowledge_ids":{"type":"array","items":{"type":"string"},"minItems":1},
				"tool_summary":{"type":"string"}
			}
		}`))
}

func (t *RestoreDocumentTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var payload types.RestoreDocumentsArgs
	if err := json.Unmarshal(args, &payload); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	return submitPending(ctx, t.backend, t.bundleScope, t.bundleTurn,
		types.AgentToolRestoreDocument, types.AgentRiskL3, func(req *types.AgentPendingPlanRequest) {
			req.Restore = &payload
		})
}

type OverwriteDocumentTool struct {
	BaseTool
	backend     WorkspaceToolBackend
	bundleScope types.AgentWorkspaceScope
	bundleTurn  *types.AgentWorkspaceTurnContext
}

func newOverwriteDocumentBase() BaseTool {
	return NewBaseTool(types.AgentToolOverwriteDocument,
		"用给定 Markdown 全文覆盖文档。L3：先返回行级变更预览与 pending_task_id，用户二次确认后才执行。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_id","content"],
			"properties":{
				"knowledge_id":{"type":"string"},
				"content":{"type":"string","description":"完整新正文"},
				"expected_version_id":{"type":"string"},
				"tool_summary":{"type":"string"}
			}
		}`))
}

func (t *OverwriteDocumentTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var payload types.OverwriteDocumentArgs
	if err := json.Unmarshal(args, &payload); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	return submitPending(ctx, t.backend, t.bundleScope, t.bundleTurn,
		types.AgentToolOverwriteDocument, types.AgentRiskL3, func(req *types.AgentPendingPlanRequest) {
			req.Overwrite = &payload
		})
}

type RevertDocumentTool struct {
	BaseTool
	backend     WorkspaceToolBackend
	bundleScope types.AgentWorkspaceScope
	bundleTurn  *types.AgentWorkspaceTurnContext
}

func newRevertDocumentBase() BaseTool {
	return NewBaseTool(types.AgentToolRevertDocument,
		"把文档前向回滚到指定历史版本（生成新的回滚版本，不移动指针）。L2：先返回预览与 pending_task_id，用户确认后才执行。",
		json.RawMessage(`{
			"type":"object",
			"required":["knowledge_id","target_version_id"],
			"properties":{
				"knowledge_id":{"type":"string"},
				"target_version_id":{"type":"string"},
				"tool_summary":{"type":"string"}
			}
		}`))
}

func (t *RevertDocumentTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var payload types.RevertDocumentArgs
	if err := json.Unmarshal(args, &payload); err != nil {
		return failedToolResult(fmt.Errorf("参数解析失败：%w", err)), nil
	}
	return submitPending(ctx, t.backend, t.bundleScope, t.bundleTurn,
		types.AgentToolRevertDocument, types.AgentRiskL2, func(req *types.AgentPendingPlanRequest) {
			req.Revert = &payload
		})
}
