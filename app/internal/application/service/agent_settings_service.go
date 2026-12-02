package service

import (
	"context"
	"strings"
	"unicode/utf8"

	werrors "gaze/internal/errors"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type agentSettingsService struct {
	repo     interfaces.AgentSettingsRepository
	userRepo interfaces.UserRepository
}

// NewAgentSettingsService creates the Agent-workspace settings service.
func NewAgentSettingsService(
	repo interfaces.AgentSettingsRepository,
	userRepo interfaces.UserRepository,
) interfaces.AgentSettingsService {
	return &agentSettingsService{repo: repo, userRepo: userRepo}
}

func (s *agentSettingsService) Get(ctx context.Context, tenantID uint64, userID string) (*types.AgentSettingsView, error) {
	settings, err := s.repo.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = defaultAgentSettings(tenantID, userID)
	}
	return types.NewAgentSettingsView(settings, s.ownerUsername(ctx, userID)), nil
}

func (s *agentSettingsService) Update(
	ctx context.Context, tenantID uint64, userID string, req *types.UpdateAgentSettingsRequest,
) (*types.AgentSettingsView, error) {
	if req == nil {
		return nil, werrors.NewValidationError("设置内容为空")
	}
	update := *req
	update.Nickname = strings.TrimSpace(update.Nickname)
	update.AgentName = strings.TrimSpace(update.AgentName)
	update.ReplyStyle = strings.TrimSpace(update.ReplyStyle)
	update.WriteMode = strings.TrimSpace(update.WriteMode)
	update.GlobalInstruction = strings.TrimSpace(update.GlobalInstruction)
	update.Persona = strings.TrimSpace(update.Persona)
	if update.ReplyStyle == "" {
		update.ReplyStyle = types.AgentReplyStyleDefault
	}
	if update.WriteMode == "" {
		update.WriteMode = types.AgentWriteModeApprove
	}
	if err := validateAgentSettingsFields(&update); err != nil {
		return nil, err
	}

	settings, err := s.repo.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = defaultAgentSettings(tenantID, userID)
	}
	settings.Nickname = update.Nickname
	settings.AgentName = update.AgentName
	settings.ReplyStyle = update.ReplyStyle
	settings.WriteMode = update.WriteMode
	settings.GlobalInstruction = update.GlobalInstruction
	settings.Persona = update.Persona
	if settings.StylePrompts == nil {
		settings.StylePrompts = types.AgentStylePrompts{}
	}
	if err := s.repo.Upsert(ctx, settings); err != nil {
		return nil, err
	}
	return types.NewAgentSettingsView(settings, s.ownerUsername(ctx, userID)), nil
}

func (s *agentSettingsService) SetStylePrompt(
	ctx context.Context, tenantID uint64, userID, style, prompt string,
) (*types.AgentSettingsView, error) {
	style = strings.TrimSpace(style)
	if style == types.AgentReplyStyleDefault {
		return nil, werrors.NewValidationError("「默认」风格不追加提示词，无需编辑")
	}
	if !types.IsValidAgentReplyStyle(style) {
		return nil, werrors.NewValidationError("未知的回复风格")
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return nil, werrors.NewValidationError("提示词不能为空；如需恢复内置请使用重置")
	}
	if utf8.RuneCountInString(prompt) > types.AgentSettingsStylePromptMax {
		return nil, werrors.NewValidationError("提示词超出长度上限")
	}

	settings, err := s.repo.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = defaultAgentSettings(tenantID, userID)
	}
	if settings.StylePrompts == nil {
		settings.StylePrompts = types.AgentStylePrompts{}
	}
	settings.StylePrompts[style] = prompt
	if err := s.repo.Upsert(ctx, settings); err != nil {
		return nil, err
	}
	return types.NewAgentSettingsView(settings, s.ownerUsername(ctx, userID)), nil
}

func (s *agentSettingsService) ResetStylePrompt(
	ctx context.Context, tenantID uint64, userID, style string,
) (*types.AgentSettingsView, error) {
	style = strings.TrimSpace(style)
	if style == types.AgentReplyStyleDefault {
		return nil, werrors.NewValidationError("「默认」风格没有内置提示词")
	}
	if !types.IsValidAgentReplyStyle(style) {
		return nil, werrors.NewValidationError("未知的回复风格")
	}

	settings, err := s.repo.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = defaultAgentSettings(tenantID, userID)
	}
	delete(settings.StylePrompts, style)
	if err := s.repo.Upsert(ctx, settings); err != nil {
		return nil, err
	}
	return types.NewAgentSettingsView(settings, s.ownerUsername(ctx, userID)), nil
}

func (s *agentSettingsService) Reset(
	ctx context.Context, tenantID uint64, userID string,
) (*types.AgentSettingsView, error) {
	if err := s.repo.Delete(ctx, userID); err != nil {
		return nil, err
	}
	return types.NewAgentSettingsView(defaultAgentSettings(tenantID, userID), s.ownerUsername(ctx, userID)), nil
}

func (s *agentSettingsService) BuildAgentSystemPrompt(
	ctx context.Context, tenantID uint64, userID string,
) (string, error) {
	return s.BuildAgentSystemPromptForMode(ctx, tenantID, userID, "")
}

func (s *agentSettingsService) BuildAgentSystemPromptForMode(
	ctx context.Context, _ uint64, userID, writeMode string,
) (string, error) {
	settings, err := s.repo.Get(ctx, userID)
	if err != nil {
		return "", err
	}
	if settings == nil {
		settings = defaultAgentSettings(0, userID)
	}
	if !types.IsValidAgentWriteMode(writeMode) {
		writeMode = types.NormalizeAgentWriteMode(settings.WriteMode)
	}
	return buildWorkspaceAgentSystemPrompt(settings, s.ownerUsername(ctx, userID), writeMode), nil
}

func (s *agentSettingsService) EffectiveWriteMode(
	ctx context.Context, _ uint64, userID, sessionMode string,
) (string, error) {
	if mode := strings.TrimSpace(sessionMode); types.IsValidAgentWriteMode(mode) {
		return mode, nil
	}
	settings, err := s.repo.Get(ctx, userID)
	if err != nil {
		return "", err
	}
	if settings != nil {
		return types.NormalizeAgentWriteMode(settings.WriteMode), nil
	}
	return types.AgentWriteModeApprove, nil
}

func (s *agentSettingsService) ownerUsername(ctx context.Context, userID string) string {
	if userID == "" {
		return ""
	}
	user, err := s.userRepo.GetUserByID(ctx, userID)
	if err != nil || user == nil {
		logger.Warnf(ctx, "agent settings: load owner %s failed: %v", userID, err)
		return ""
	}
	return strings.TrimSpace(user.Username)
}

func defaultAgentSettings(tenantID uint64, userID string) *types.AgentSettings {
	return &types.AgentSettings{
		UserID:       userID,
		TenantID:     tenantID,
		ReplyStyle:   types.AgentReplyStyleDefault,
		WriteMode:    types.AgentWriteModeApprove,
		StylePrompts: types.AgentStylePrompts{},
	}
}

func validateAgentSettingsFields(req *types.UpdateAgentSettingsRequest) error {
	if utf8.RuneCountInString(req.Nickname) > types.AgentSettingsNameMaxRunes {
		return werrors.NewValidationError("称呼超出长度上限")
	}
	if utf8.RuneCountInString(req.AgentName) > types.AgentSettingsNameMaxRunes {
		return werrors.NewValidationError("智能体名字超出长度上限")
	}
	if !types.IsValidAgentReplyStyle(req.ReplyStyle) {
		return werrors.NewValidationError("未知的回复风格")
	}
	if !types.IsValidAgentWriteMode(req.WriteMode) {
		return werrors.NewValidationError("未知的写入模式")
	}
	if utf8.RuneCountInString(req.GlobalInstruction) > types.AgentSettingsInstructionMax {
		return werrors.NewValidationError("全局指令超出长度上限")
	}
	if utf8.RuneCountInString(req.Persona) > types.AgentSettingsPersonaMax {
		return werrors.NewValidationError("角色设定超出长度上限")
	}
	return nil
}
