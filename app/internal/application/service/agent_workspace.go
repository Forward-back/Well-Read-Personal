package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"gaze/internal/agent"
	agenttools "gaze/internal/agent/tools"
	appconfig "gaze/internal/config"
	"gaze/internal/engine"
	werrors "gaze/internal/errors"
	"gaze/internal/event"
	"gaze/internal/logger"
	"gaze/internal/models/chat"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

const (
	agentWorkspaceMaxEditsPerTurn = 3
	agentWorkspaceHistoryTurns    = 8
	agentWorkspaceToolOutputChars = 60000
)

type agentWorkspaceService struct {
	cfg           *appconfig.Config
	workspaceRepo interfaces.AgentWorkspaceRepository
	sessionRepo   interfaces.SessionRepository
	messageRepo   interfaces.MessageRepository
	kbService     interfaces.KnowledgeBaseService
	knowledgeRepo interfaces.KnowledgeRepository
	agentDocs     interfaces.AgentDocumentService
	pending       interfaces.AgentPendingService
	modelService  interfaces.ModelService
	ragEngine     engine.RAGEngine
	docVersions   interfaces.DocumentVersionService
	agentSettings interfaces.AgentSettingsService
}

// NewAgentWorkspaceService creates the Agent-workspace session and run service.
func NewAgentWorkspaceService(
	cfg *appconfig.Config,
	workspaceRepo interfaces.AgentWorkspaceRepository,
	sessionRepo interfaces.SessionRepository,
	messageRepo interfaces.MessageRepository,
	kbService interfaces.KnowledgeBaseService,
	knowledgeRepo interfaces.KnowledgeRepository,
	agentDocs interfaces.AgentDocumentService,
	pending interfaces.AgentPendingService,
	modelService interfaces.ModelService,
	ragEngine engine.RAGEngine,
	docVersions interfaces.DocumentVersionService,
	agentSettings interfaces.AgentSettingsService,
) interfaces.AgentWorkspaceService {
	return &agentWorkspaceService{
		cfg:           cfg,
		workspaceRepo: workspaceRepo,
		sessionRepo:   sessionRepo,
		messageRepo:   messageRepo,
		kbService:     kbService,
		knowledgeRepo: knowledgeRepo,
		agentDocs:     agentDocs,
		pending:       pending,
		modelService:  modelService,
		ragEngine:     ragEngine,
		docVersions:   docVersions,
		agentSettings: agentSettings,
	}
}

func workspaceCaller(ctx context.Context) (uint64, string, error) {
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok || tenantID == 0 {
		return 0, "", werrors.NewUnauthorizedError("未登录")
	}
	userID, _ := types.UserIDFromContext(ctx)
	return tenantID, userID, nil
}

func (s *agentWorkspaceService) CreateWorkspace(
	ctx context.Context, req *types.CreateAgentWorkspaceRequest,
) (*types.AgentWorkspaceView, error) {
	tenantID, userID, err := workspaceCaller(ctx)
	if err != nil {
		return nil, err
	}
	kbIDs, knowledgeIDs, err := s.validateWorkspaceScope(ctx, tenantID, req.KnowledgeBaseIDs, req.KnowledgeIDs)
	if err != nil {
		return nil, err
	}
	workspace, err := s.newWorkspaceRecord(ctx, tenantID, userID, req.Title, kbIDs, knowledgeIDs)
	if err != nil {
		return nil, err
	}
	return s.workspaceView(ctx, workspace), nil
}

func (s *agentWorkspaceService) ListWorkspaces(
	ctx context.Context,
) ([]*types.AgentWorkspaceView, error) {
	tenantID, userID, err := workspaceCaller(ctx)
	if err != nil {
		return nil, err
	}
	workspaces, err := s.workspaceRepo.List(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	views := make([]*types.AgentWorkspaceView, 0, len(workspaces))
	for _, workspace := range workspaces {
		views = append(views, s.workspaceView(ctx, workspace))
	}
	return views, nil
}

func (s *agentWorkspaceService) GetWorkspace(
	ctx context.Context, id string,
) (*types.AgentWorkspaceView, error) {
	workspace, err := s.ownedWorkspace(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.workspaceView(ctx, workspace), nil
}

func (s *agentWorkspaceService) UpdateWorkspace(
	ctx context.Context, id string, req *types.UpdateAgentWorkspaceRequest,
) (*types.AgentWorkspaceView, error) {
	workspace, err := s.ownedWorkspace(ctx, id)
	if err != nil {
		return nil, err
	}
	tenantID, userID, _ := workspaceCaller(ctx)
	title := ""
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
	}
	kbIDs := workspace.KnowledgeBaseIDs
	knowledgeIDs := workspace.KnowledgeIDs
	if req.KnowledgeBaseIDs != nil {
		validatedKBs, validatedDocs, err := s.validateWorkspaceScope(
			ctx, tenantID, req.KnowledgeBaseIDs, req.KnowledgeIDs,
		)
		if err != nil {
			return nil, err
		}
		kbIDs = validatedKBs
		knowledgeIDs = validatedDocs
	}
	if _, err := s.workspaceRepo.Update(
		ctx, tenantID, userID, id, title,
		[]string(kbIDs), []string(knowledgeIDs),
	); err != nil {
		return nil, err
	}
	refreshed, err := s.ownedWorkspace(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.workspaceView(ctx, refreshed), nil
}

func (s *agentWorkspaceService) DeleteWorkspace(ctx context.Context, id string) error {
	workspace, err := s.ownedWorkspace(ctx, id)
	if err != nil {
		return err
	}
	tenantID, userID, _ := workspaceCaller(ctx)
	if err := s.workspaceRepo.DeleteCascade(ctx, tenantID, userID, workspace.ID); err != nil {
		return werrors.NewNotFoundError("工作区不存在")
	}
	return nil
}

func (s *agentWorkspaceService) CreateSession(
	ctx context.Context, req *types.CreateAgentWorkspaceSessionRequest,
) (*types.AgentWorkspaceSessionView, error) {
	tenantID, userID, err := workspaceCaller(ctx)
	if err != nil {
		return nil, err
	}
	var workspace *types.AgentWorkspace
	if workspaceID := strings.TrimSpace(req.WorkspaceID); workspaceID != "" {
		workspace, err = s.ownedWorkspace(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
	} else {
		// Legacy create-session callers still pass KB ids; give them a
		// workspace so every Agent session has an owner.
		kbIDs, knowledgeIDs, err := s.validateWorkspaceScope(ctx, tenantID, req.KnowledgeBaseIDs, req.KnowledgeIDs)
		if err != nil {
			return nil, err
		}
		title := strings.TrimSpace(req.Title)
		workspace, err = s.newWorkspaceRecord(ctx, tenantID, userID, title, kbIDs, knowledgeIDs)
		if err != nil {
			return nil, err
		}
	}
	modelID, err := s.validateModel(ctx, req.ModelID)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "新会话"
	}
	state := &types.SessionLastRequestState{
		ModelID:          modelID,
		KnowledgeBaseIDs: workspace.KnowledgeBaseIDs,
		KnowledgeIDs:     workspace.KnowledgeIDs,
	}
	session := &types.Session{
		ID:               uuid.NewString(),
		TenantID:         tenantID,
		UserID:           userID,
		Title:            title,
		Surface:          types.AgentWorkspaceSurface,
		WorkspaceID:      workspace.ID,
		SummaryModelID:   modelID,
		LastRequestState: state,
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}
	if _, err := s.sessionRepo.Create(ctx, session); err != nil {
		return nil, err
	}
	return sessionView(session, workspace), nil
}

func (s *agentWorkspaceService) ListSessions(
	ctx context.Context, page *types.Pagination, keyword, workspaceID string,
) ([]*types.AgentWorkspaceSessionView, int64, error) {
	tenantID, userID, err := workspaceCaller(ctx)
	if err != nil {
		return nil, 0, err
	}
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID != "" {
		if _, err := s.ownedWorkspace(ctx, workspaceID); err != nil {
			return nil, 0, err
		}
	}
	if page == nil {
		page = &types.Pagination{Page: 1, PageSize: 20}
	}
	items, total, err := s.sessionRepo.QueryPaged(ctx, &types.SessionListQuery{
		TenantID:    tenantID,
		UserID:      userID,
		Keyword:     keyword,
		Surface:     types.AgentWorkspaceSurface,
		WorkspaceID: workspaceID,
		Page:        page.GetPage(),
		PageSize:    page.GetPageSize(),
	})
	if err != nil {
		return nil, 0, err
	}
	lookup, err := s.workspaceLookup(ctx, tenantID, userID)
	if err != nil {
		return nil, 0, err
	}
	views := make([]*types.AgentWorkspaceSessionView, 0, len(items))
	for _, item := range items {
		views = append(views, sessionView(&item.Session, lookup[item.WorkspaceID]))
	}
	return views, total, nil
}

func (s *agentWorkspaceService) GetSession(
	ctx context.Context, id string,
) (*types.AgentWorkspaceSessionView, error) {
	session, err := s.ownedSession(ctx, id)
	if err != nil {
		return nil, err
	}
	workspace, _ := s.workspaceRepo.Get(ctx, session.TenantID, session.UserID, session.WorkspaceID)
	return sessionView(session, workspace), nil
}

func (s *agentWorkspaceService) UpdateSession(
	ctx context.Context, id string, req *types.UpdateAgentWorkspaceSessionRequest,
) (*types.AgentWorkspaceSessionView, error) {
	session, err := s.ownedSession(ctx, id)
	if err != nil {
		return nil, err
	}
	tenantID, userID, _ := workspaceCaller(ctx)
	state := session.LastRequestState
	if state == nil {
		state = &types.SessionLastRequestState{}
	}
	title := ""
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
	}
	modelID := session.SummaryModelID
	if req.ModelID != nil && strings.TrimSpace(*req.ModelID) != "" {
		modelID, err = s.validateModel(ctx, *req.ModelID)
		if err != nil {
			return nil, err
		}
	}
	state.ModelID = modelID
	if _, err := s.sessionRepo.UpdateAgentWorkspace(ctx, tenantID, userID, id, title, modelID, state); err != nil {
		return nil, err
	}
	if req.IsPinned != nil {
		if _, err := s.sessionRepo.SetPinned(ctx, tenantID, userID, id, *req.IsPinned); err != nil {
			return nil, err
		}
	}
	refreshed, err := s.ownedSession(ctx, id)
	if err != nil {
		return nil, err
	}
	workspace, _ := s.workspaceRepo.Get(ctx, tenantID, userID, refreshed.WorkspaceID)
	return sessionView(refreshed, workspace), nil
}

func (s *agentWorkspaceService) DeleteSession(ctx context.Context, id string) error {
	if _, err := s.ownedSession(ctx, id); err != nil {
		return err
	}
	tenantID, userID, _ := workspaceCaller(ctx)
	_, err := s.sessionRepo.Delete(ctx, tenantID, userID, id)
	return err
}

func (s *agentWorkspaceService) ListMessages(
	ctx context.Context, id string, page, pageSize int,
) ([]*types.Message, error) {
	if _, err := s.ownedSession(ctx, id); err != nil {
		return nil, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 100
	}
	return s.messageRepo.GetMessagesBySession(ctx, id, page, pageSize)
}

// RunTurn drives one workspace conversation turn on the shared agent runtime.
func (s *agentWorkspaceService) RunTurn(
	ctx context.Context, session *types.Session, assistantMessageID, query string, bus *event.EventBus,
) error {
	if session == nil || session.Surface != types.AgentWorkspaceSurface {
		return werrors.NewNotFoundError("会话不存在")
	}
	if strings.TrimSpace(query) == "" {
		return werrors.NewValidationError("问题不能为空")
	}
	state := session.LastRequestState
	kbIDs := []string(nil)
	knowledgeIDs := []string(nil)
	if session.WorkspaceID != "" {
		workspace, err := s.workspaceRepo.Get(ctx, session.TenantID, session.UserID, session.WorkspaceID)
		if err == nil && workspace != nil {
			kbIDs = workspace.KnowledgeBaseIDs
			knowledgeIDs = workspace.KnowledgeIDs
		}
	}
	if len(kbIDs) == 0 && state != nil {
		kbIDs = state.KnowledgeBaseIDs
		knowledgeIDs = state.KnowledgeIDs
	}
	if len(kbIDs) == 0 {
		return werrors.NewValidationError("会话缺少知识库范围")
	}
	modelID := strings.TrimSpace(session.SummaryModelID)
	if modelID == "" && state != nil {
		modelID = strings.TrimSpace(state.ModelID)
	}
	if modelID == "" {
		return werrors.NewValidationError("会话未选择模型")
	}
	chatModel, err := s.modelService.GetChatModel(ctx, modelID)
	if err != nil {
		return fmt.Errorf("加载模型失败：%w", err)
	}
	modelContextWindow := 0
	if info, err := s.modelService.GetModelByID(ctx, modelID); err == nil && info != nil {
		modelContextWindow = info.Parameters.ContextWindow
	}
	kbInfos := make([]*agent.KnowledgeBaseInfo, 0, len(kbIDs))
	for _, kbID := range kbIDs {
		kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
		if err != nil || kb == nil {
			continue
		}
		kbInfos = append(kbInfos, &agent.KnowledgeBaseInfo{
			ID:           kb.ID,
			Name:         kb.Name,
			Type:         kb.Type,
			Description:  kb.Description,
			Capabilities: []string{"chunks"},
		})
	}
	systemPrompt, err := s.agentSettings.BuildAgentSystemPrompt(ctx, session.TenantID, session.UserID)
	if err != nil {
		return fmt.Errorf("加载智能体设置失败：%w", err)
	}
	citationDisabled := false
	agentCfg := &types.AgentConfig{
		MaxIterations:         12,
		AllowedTools:          types.AgentWorkspaceToolNames,
		Temperature:           0.2,
		KnowledgeBases:        kbIDs,
		KnowledgeIDs:          knowledgeIDs,
		UseCustomSystemPrompt: true,
		SystemPrompt:          systemPrompt,
		MultiTurnEnabled:      true,
		HistoryTurns:          agentWorkspaceHistoryTurns,
		CitationEnabled:       &citationDisabled,
		MaxToolOutputChars:    agentWorkspaceToolOutputChars,
		MaxContextTokens:      types.AgentMaxContextTokens(0, modelContextWindow),
	}

	turn := &types.AgentWorkspaceTurnContext{
		SessionID:   session.ID,
		MessageID:   assistantMessageID,
		ChatModelID: modelID,
	}
	scope := types.AgentWorkspaceScope{
		TenantID:         session.TenantID,
		UserID:           session.UserID,
		KnowledgeBaseIDs: kbIDs,
		KnowledgeIDs:     knowledgeIDs,
	}
	backend := &workspaceTurnBackend{svc: s, scope: scope, turn: turn, chatModel: chatModel}
	registry := agenttools.NewToolRegistry()
	registry.SetMaxToolOutputSize(agentWorkspaceToolOutputChars)
	agenttools.RegisterWorkspaceTools(registry, agenttools.NewWorkspaceTools(backend, scope, turn))

	engineInstance := agent.NewAgentEngine(
		agentCfg, chatModel, registry, bus, kbInfos, nil, session.ID, systemPrompt,
	)
	if engineInstance == nil {
		return fmt.Errorf("Agent 引擎初始化失败")
	}
	engineInstance.SetAppConfig(s.cfg)

	history, err := LoadAgentHistory(ctx, s.messageRepo, session.ID, agentWorkspaceHistoryTurns)
	if err != nil {
		logger.Warnf(ctx, "agent workspace: load history failed: %v", err)
		history = []chat.Message{}
	}
	if _, err := engineInstance.Execute(ctx, session.ID, assistantMessageID, query, history); err != nil {
		return err
	}
	return nil
}

func (s *agentWorkspaceService) ownedSession(ctx context.Context, id string) (*types.Session, error) {
	tenantID, userID, err := workspaceCaller(ctx)
	if err != nil {
		return nil, err
	}
	session, err := s.sessionRepo.Get(ctx, tenantID, userID, id)
	if err != nil || session == nil || session.Surface != types.AgentWorkspaceSurface {
		return nil, werrors.NewNotFoundError("会话不存在")
	}
	return session, nil
}

func (s *agentWorkspaceService) validateWorkspaceScope(
	ctx context.Context, tenantID uint64, kbIDs, knowledgeIDs []string,
) ([]string, []string, error) {
	kbs := wsUniqueStrings(kbIDs)
	if len(kbs) == 0 {
		return nil, nil, werrors.NewValidationError("请至少选择一个知识库")
	}
	for _, kbID := range kbs {
		kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
		if err != nil || kb == nil || kb.TenantID != tenantID {
			return nil, nil, werrors.NewValidationError("知识库不存在：" + kbID)
		}
		if kb.Type == types.KnowledgeBaseTypeFAQ {
			return nil, nil, werrors.NewValidationError("Agent 工作区暂不支持 FAQ 知识库")
		}
	}
	docs := wsUniqueStrings(knowledgeIDs)
	if len(docs) > 0 {
		rows, err := s.knowledgeRepo.GetKnowledgeBatch(ctx, tenantID, docs)
		if err != nil || len(rows) != len(docs) {
			return nil, nil, werrors.NewValidationError("部分文档不存在")
		}
		allowed := map[string]bool{}
		for _, kbID := range kbs {
			allowed[kbID] = true
		}
		for _, row := range rows {
			if !allowed[row.KnowledgeBaseID] {
				return nil, nil, werrors.NewValidationError("文档不在所选知识库范围内：" + row.ID)
			}
		}
	}
	return kbs, docs, nil
}

func (s *agentWorkspaceService) validateModel(ctx context.Context, modelID string) (string, error) {
	validatedModel := strings.TrimSpace(modelID)
	if validatedModel != "" {
		model, err := s.modelService.GetModelByID(ctx, validatedModel)
		if err != nil || model == nil {
			return "", werrors.NewValidationError("模型不存在：" + validatedModel)
		}
		if model.Type != types.ModelTypeKnowledgeQA {
			return "", werrors.NewValidationError("请选择知识问答模型")
		}
		return validatedModel, nil
	}
	models, err := s.modelService.ListModels(ctx)
	if err != nil {
		return "", err
	}
	for _, model := range models {
		if model.Type == types.ModelTypeKnowledgeQA {
			return model.ID, nil
		}
	}
	return "", werrors.NewValidationError("请先在模型设置中配置知识问答模型")
}

func (s *agentWorkspaceService) ownedWorkspace(
	ctx context.Context, id string,
) (*types.AgentWorkspace, error) {
	tenantID, userID, err := workspaceCaller(ctx)
	if err != nil {
		return nil, err
	}
	workspace, err := s.workspaceRepo.Get(ctx, tenantID, userID, id)
	if err != nil || workspace == nil {
		return nil, werrors.NewNotFoundError("工作区不存在")
	}
	return workspace, nil
}

func (s *agentWorkspaceService) newWorkspaceRecord(
	ctx context.Context, tenantID uint64, userID, title string, kbIDs, knowledgeIDs []string,
) (*types.AgentWorkspace, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "新工作区"
	}
	now := time.Now()
	workspace := &types.AgentWorkspace{
		ID:               uuid.NewString(),
		TenantID:         tenantID,
		UserID:           userID,
		Title:            title,
		KnowledgeBaseIDs: types.StringArray(kbIDs),
		KnowledgeIDs:     types.StringArray(knowledgeIDs),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.workspaceRepo.Create(ctx, workspace); err != nil {
		return nil, err
	}
	return workspace, nil
}

func (s *agentWorkspaceService) workspaceLookup(
	ctx context.Context, tenantID uint64, userID string,
) (map[string]*types.AgentWorkspace, error) {
	rows, err := s.workspaceRepo.List(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	lookup := make(map[string]*types.AgentWorkspace, len(rows))
	for _, row := range rows {
		lookup[row.ID] = row
	}
	return lookup, nil
}

func (s *agentWorkspaceService) workspaceView(
	ctx context.Context, workspace *types.AgentWorkspace,
) *types.AgentWorkspaceView {
	var count int64
	if workspace != nil {
		_, total, err := s.sessionRepo.QueryPaged(ctx, &types.SessionListQuery{
			TenantID:    workspace.TenantID,
			UserID:      workspace.UserID,
			Surface:     types.AgentWorkspaceSurface,
			WorkspaceID: workspace.ID,
			Page:        1,
			PageSize:    1,
		})
		if err == nil {
			count = total
		}
	}
	view := &types.AgentWorkspaceView{SessionCount: count}
	if workspace != nil {
		view.ID = workspace.ID
		view.Title = workspace.Title
		view.KnowledgeBaseIDs = append([]string(nil), workspace.KnowledgeBaseIDs...)
		view.KnowledgeIDs = append([]string(nil), workspace.KnowledgeIDs...)
		view.CreatedAt = workspace.CreatedAt
		view.UpdatedAt = workspace.UpdatedAt
	}
	return view
}

func sessionView(session *types.Session, workspace *types.AgentWorkspace) *types.AgentWorkspaceSessionView {
	view := &types.AgentWorkspaceSessionView{
		ID:          session.ID,
		WorkspaceID: session.WorkspaceID,
		Title:       session.Title,
		Surface:     session.Surface,
		ModelID:     session.SummaryModelID,
		IsPinned:    session.IsPinned,
		PinnedAt:    session.PinnedAt,
		CreatedAt:   session.CreatedAt,
		UpdatedAt:   session.UpdatedAt,
	}
	if workspace != nil {
		view.KnowledgeBaseIDs = append([]string(nil), workspace.KnowledgeBaseIDs...)
		view.KnowledgeIDs = append([]string(nil), workspace.KnowledgeIDs...)
	} else if state := session.LastRequestState; state != nil {
		view.KnowledgeBaseIDs = state.KnowledgeBaseIDs
		view.KnowledgeIDs = state.KnowledgeIDs
	}
	if state := session.LastRequestState; state != nil && view.ModelID == "" {
		view.ModelID = state.ModelID
	}
	return view
}

func wsUniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

func wsContainsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
