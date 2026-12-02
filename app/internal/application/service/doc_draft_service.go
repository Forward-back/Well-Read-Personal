package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	werrors "gaze/internal/errors"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type documentDraftService struct {
	drafts      interfaces.DocumentDraftRepository
	knowledge   interfaces.KnowledgeRepository
	docVersions interfaces.DocumentVersionService
	docs        interfaces.AgentDocumentService
}

// NewDocumentDraftService creates the manual Markdown draft service.
func NewDocumentDraftService(
	drafts interfaces.DocumentDraftRepository,
	knowledge interfaces.KnowledgeRepository,
	docVersions interfaces.DocumentVersionService,
	docs interfaces.AgentDocumentService,
) interfaces.DocumentDraftService {
	return &documentDraftService{
		drafts:      drafts,
		knowledge:   knowledge,
		docVersions: docVersions,
		docs:        docs,
	}
}

func (s *documentDraftService) Get(
	ctx context.Context, knowledgeID string,
) (*types.DocDraftView, error) {
	tenantID, userID, err := draftCaller(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.ensureEditable(ctx, tenantID, knowledgeID); err != nil {
		return nil, err
	}
	draft, err := s.drafts.Get(ctx, tenantID, userID, knowledgeID)
	if err != nil {
		if errors.Is(err, interfaces.ErrDocDraftNotFound) {
			return nil, nil
		}
		return nil, err
	}
	latest, _ := s.docVersions.LatestVersion(ctx, tenantID, knowledgeID)
	return draftView(draft, latest), nil
}

func (s *documentDraftService) Save(
	ctx context.Context, knowledgeID string, req *types.SaveDocDraftRequest,
) (*types.DocDraftView, error) {
	tenantID, userID, err := draftCaller(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, werrors.NewValidationError("缺少草稿内容")
	}
	if err := s.ensureEditable(ctx, tenantID, knowledgeID); err != nil {
		return nil, err
	}
	if len([]rune(req.Content)) > manualContentMaxLength {
		return nil, werrors.NewValidationError(fmt.Sprintf("文档超过长度限制（最多%d个字符）", manualContentMaxLength))
	}
	baseVersionID := strings.TrimSpace(req.BaseVersionID)
	latest, err := s.docVersions.LatestVersion(ctx, tenantID, knowledgeID)
	if err != nil {
		return nil, err
	}
	existing, err := s.drafts.Get(ctx, tenantID, userID, knowledgeID)
	if err != nil && !errors.Is(err, interfaces.ErrDocDraftNotFound) {
		return nil, err
	}
	if baseVersionID == "" {
		if existing != nil {
			baseVersionID = existing.BaseVersionID
		} else if latest != nil {
			baseVersionID = latest.ID
		}
	}
	if latest != nil && baseVersionID != "" && latest.ID != baseVersionID {
		return nil, werrors.NewConflictError(fmt.Sprintf(
			"文档已被修改，当前版本 %s；请先处理草稿冲突", latest.VersionLabel,
		))
	}
	now := time.Now()
	draft := &types.DocDraft{
		ID:            uuid.NewString(),
		TenantID:      tenantID,
		UserID:        userID,
		KnowledgeID:   knowledgeID,
		BaseVersionID: baseVersionID,
		Content:       req.Content,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if existing != nil {
		draft.ConflictContent = existing.ConflictContent
		draft.ConflictBaseVersionID = existing.ConflictBaseVersionID
		draft.ConflictVersionID = existing.ConflictVersionID
		draft.ConflictCreatedAt = existing.ConflictCreatedAt
	}
	saved, err := s.drafts.Upsert(ctx, draft)
	if err != nil {
		return nil, err
	}
	return draftView(saved, latest), nil
}

func (s *documentDraftService) Delete(ctx context.Context, knowledgeID string) error {
	tenantID, userID, err := draftCaller(ctx)
	if err != nil {
		return err
	}
	if err := s.ensureEditable(ctx, tenantID, knowledgeID); err != nil {
		return err
	}
	return s.drafts.Delete(ctx, tenantID, userID, knowledgeID)
}

func (s *documentDraftService) Commit(
	ctx context.Context, knowledgeID string, req *types.CommitDocDraftRequest,
) (*types.DocDraftCommitResult, error) {
	tenantID, userID, err := draftCaller(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.ensureEditable(ctx, tenantID, knowledgeID); err != nil {
		return nil, err
	}
	draft, draftErr := s.drafts.Get(ctx, tenantID, userID, knowledgeID)
	if draftErr != nil && !errors.Is(draftErr, interfaces.ErrDocDraftNotFound) {
		return nil, draftErr
	}
	content := ""
	baseVersionID := ""
	if req != nil {
		content = req.Content
		baseVersionID = strings.TrimSpace(req.BaseVersionID)
	}
	if content == "" && draft != nil {
		content = draft.Content
	}
	if baseVersionID == "" && draft != nil {
		baseVersionID = draft.BaseVersionID
	}
	if strings.TrimSpace(content) == "" {
		return nil, werrors.NewValidationError("文档内容不能为空")
	}
	latest, _ := s.docVersions.LatestVersion(ctx, tenantID, knowledgeID)
	if baseVersionID != "" && latest != nil && latest.ID != baseVersionID {
		return nil, werrors.NewConflictError(
			fmt.Sprintf("文档已被修改，当前版本 %s，请重新加载后再提交", latest.VersionLabel),
		)
	}
	message := "人工编辑提交"
	if req != nil && strings.TrimSpace(req.Message) != "" {
		message = strings.TrimSpace(req.Message)
	}
	version, err := s.docs.CommitAgentMarkdown(ctx, &types.AgentMarkdownCommitRequest{
		KnowledgeID:       knowledgeID,
		ActorID:           userID,
		SourceType:        types.DocVersionSourceUserEdit,
		Markdown:          content,
		ExpectedVersionID: baseVersionID,
		Description:       message,
	})
	if err != nil {
		return nil, err
	}
	if deleteErr := s.drafts.Delete(ctx, tenantID, userID, knowledgeID); deleteErr != nil {
		logger.Warnf(ctx, "document draft: clear after commit failed: %v", deleteErr)
	}
	return &types.DocDraftCommitResult{KnowledgeID: knowledgeID, Version: version}, nil
}

func (s *documentDraftService) ActivateConflict(
	ctx context.Context, knowledgeID string, _ *types.ActivateDocDraftConflictRequest,
) (*types.DocDraftConflictActivation, error) {
	tenantID, userID, err := draftCaller(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.ensureEditable(ctx, tenantID, knowledgeID); err != nil {
		return nil, err
	}
	draft, err := s.drafts.Get(ctx, tenantID, userID, knowledgeID)
	if err != nil {
		if errors.Is(err, interfaces.ErrDocDraftNotFound) {
			return nil, werrors.NewNotFoundError("草稿不存在")
		}
		return nil, err
	}
	if draft == nil {
		return nil, werrors.NewNotFoundError("草稿不存在")
	}
	latestDoc, err := s.docs.GetDocumentContent(ctx, knowledgeID, "")
	if err != nil {
		return nil, err
	}
	if latestDoc.Version == nil {
		return nil, werrors.NewValidationError("文档尚无版本，无法合并")
	}
	if draft.BaseVersionID == latestDoc.Version.ID {
		latest, _ := s.docVersions.LatestVersion(ctx, tenantID, knowledgeID)
		return &types.DocDraftConflictActivation{
			Draft: draftView(draft, latest), LatestContent: latestDoc.Markdown,
			LatestVersion: latestDoc.Version,
		}, nil
	}
	if draft.ConflictVersionID == "" {
		draft.ConflictContent = draft.Content
		draft.ConflictBaseVersionID = draft.BaseVersionID
		now := time.Now()
		draft.ConflictCreatedAt = &now
	} else {
		// Re-activation: the draft body may hold merge edits made since the
		// first activation. Compare against the version it was edited on so
		// those edits become the snapshot instead of being overwritten.
		baseMarkdown := ""
		if draft.BaseVersionID != "" {
			baseDoc, baseErr := s.docs.GetDocumentContent(ctx, knowledgeID, draft.BaseVersionID)
			if baseErr != nil {
				return nil, baseErr
			}
			baseMarkdown = baseDoc.Markdown
		}
		if draft.Content != baseMarkdown {
			draft.ConflictContent = draft.Content
			draft.ConflictBaseVersionID = draft.BaseVersionID
			now := time.Now()
			draft.ConflictCreatedAt = &now
		}
	}
	draft.ConflictVersionID = latestDoc.Version.ID
	draft.Content = latestDoc.Markdown
	draft.BaseVersionID = latestDoc.Version.ID
	draft.UpdatedAt = time.Now()
	saved, err := s.drafts.Upsert(ctx, draft)
	if err != nil {
		return nil, err
	}
	latest, _ := s.docVersions.LatestVersion(ctx, tenantID, knowledgeID)
	view := draftView(saved, latest)
	return &types.DocDraftConflictActivation{
		Draft: view, LatestContent: latestDoc.Markdown,
		LatestVersion: latestDoc.Version, Conflict: view.Conflict,
	}, nil
}

func (s *documentDraftService) ensureEditable(ctx context.Context, tenantID uint64, knowledgeID string) error {
	if strings.TrimSpace(knowledgeID) == "" {
		return werrors.NewValidationError("缺少文档 ID")
	}
	knowledge, err := s.knowledge.GetKnowledgeByID(ctx, tenantID, knowledgeID)
	if err != nil || knowledge == nil || knowledge.TenantID != tenantID {
		return werrors.NewNotFoundError("文档不存在")
	}
	if knowledge.Type == types.KnowledgeTypeFAQ {
		return werrors.NewValidationError("FAQ 文档不支持人工编辑")
	}
	return nil
}

func draftCaller(ctx context.Context) (uint64, string, error) {
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return 0, "", err
	}
	userID, _ := types.UserIDFromContext(ctx)
	return tenantID, userID, nil
}

func draftView(draft *types.DocDraft, latest *types.DocVersion) *types.DocDraftView {
	if draft == nil {
		return nil
	}
	view := &types.DocDraftView{
		KnowledgeID:   draft.KnowledgeID,
		Content:       draft.Content,
		BaseVersionID: draft.BaseVersionID,
		UpdatedAt:     draft.UpdatedAt,
	}
	if latest != nil {
		view.LatestVersionID = latest.ID
		view.LatestVersionLabel = latest.VersionLabel
		view.Locked = draft.BaseVersionID != "" && latest.ID != draft.BaseVersionID
	}
	if draft.ConflictVersionID != "" {
		created := time.Time{}
		if draft.ConflictCreatedAt != nil {
			created = *draft.ConflictCreatedAt
		}
		view.Conflict = &types.DocDraftConflictView{
			Content: draft.ConflictContent, BaseVersionID: draft.ConflictBaseVersionID,
			VersionID: draft.ConflictVersionID, CreatedAt: created,
		}
	}
	return view
}
