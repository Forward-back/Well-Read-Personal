package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gaze/internal/application/repository"
	"gaze/internal/engine"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/google/uuid"
)

type documentVersionService struct {
	repo          interfaces.DocumentVersionRepository
	chunkRepo     interfaces.ChunkRepository
	knowledgeRepo interfaces.KnowledgeRepository
	graphRepo     interfaces.KnowledgeGraphRepository
	ragEngine     engine.RAGEngine
	assetService  interfaces.KnowledgeAssetService
}

// NewDocumentVersionService creates the immutable document snapshot service.
func NewDocumentVersionService(
	repo interfaces.DocumentVersionRepository,
	chunkRepo interfaces.ChunkRepository,
	knowledgeRepo interfaces.KnowledgeRepository,
	graphRepo interfaces.KnowledgeGraphRepository,
	ragEngine engine.RAGEngine,
	assetService interfaces.KnowledgeAssetService,
) interfaces.DocumentVersionService {
	return &documentVersionService{
		repo:          repo,
		chunkRepo:     chunkRepo,
		knowledgeRepo: knowledgeRepo,
		graphRepo:     graphRepo,
		ragEngine:     ragEngine,
		assetService:  assetService,
	}
}

func versionLabel(seq int) string { return fmt.Sprintf("V1.%d", seq) }

func (s *documentVersionService) nextVersion(
	ctx context.Context, tenantID uint64, kbID, knowledgeID, sourceType, sourceID, title, description, actorID string,
) (*types.DocVersion, error) {
	seq := 0
	if latest, err := s.repo.GetLatestDocVersion(ctx, tenantID, knowledgeID); err == nil && latest != nil {
		seq = latest.VersionSeq + 1
	} else if !errors.Is(err, repository.ErrDocVersionNotFound) {
		return nil, err
	}
	return &types.DocVersion{
		ID:              uuid.NewString(),
		TenantID:        tenantID,
		KnowledgeBaseID: kbID,
		KnowledgeID:     knowledgeID,
		VersionSeq:      seq,
		VersionLabel:    versionLabel(seq),
		SourceType:      sourceType,
		SourceID:        sourceID,
		Title:           title,
		Description:     description,
		CreatedBy:       actorID,
		CreatedAt:       time.Now(),
	}, nil
}

func (s *documentVersionService) EnsureInitialVersion(
	ctx context.Context, tenantID uint64, kbID, knowledgeID, actorID string,
) (*types.DocVersion, error) {
	latest, err := s.repo.GetLatestDocVersion(ctx, tenantID, knowledgeID)
	if err == nil && latest != nil {
		return latest, nil
	}
	if err != nil && !errors.Is(err, repository.ErrDocVersionNotFound) {
		return nil, err
	}
	version, err := s.CreateVersion(ctx, tenantID, kbID, knowledgeID,
		types.DocVersionSourceUpload, "", "初始导入", "文档基线快照", actorID)
	if err != nil {
		// A concurrent caller may have created V1.0 first.
		if again, getErr := s.repo.GetLatestDocVersion(ctx, tenantID, knowledgeID); getErr == nil && again != nil {
			return again, nil
		}
		return nil, err
	}
	return version, nil
}

func (s *documentVersionService) CreateVersion(
	ctx context.Context, tenantID uint64, kbID, knowledgeID, sourceType, sourceID, title, description, actorID string,
) (*types.DocVersion, error) {
	return s.createVersionInternal(ctx, tenantID, kbID, knowledgeID,
		sourceType, sourceID, title, description, actorID, types.DocVersionAudit{})
}

func (s *documentVersionService) CreateVersionWithAudit(
	ctx context.Context, tenantID uint64, kbID, knowledgeID,
	sourceType, sourceID, title, description, actorID string,
	audit types.DocVersionAudit,
) (*types.DocVersion, error) {
	return s.createVersionInternal(ctx, tenantID, kbID, knowledgeID,
		sourceType, sourceID, title, description, actorID, audit)
}

func (s *documentVersionService) createVersionInternal(
	ctx context.Context, tenantID uint64, kbID, knowledgeID,
	sourceType, sourceID, title, description, actorID string,
	audit types.DocVersionAudit,
) (*types.DocVersion, error) {
	version, err := s.nextVersion(ctx, tenantID, kbID, knowledgeID, sourceType, sourceID, title, description, actorID)
	if err != nil {
		return nil, err
	}
	version.SessionID = audit.SessionID
	version.MessageID = audit.MessageID
	version.ToolName = audit.ToolName
	version.PendingTaskID = audit.PendingTaskID
	chunks, err := s.chunkRepo.ListChunksByKnowledgeID(ctx, tenantID, knowledgeID)
	if err != nil {
		return nil, err
	}
	snaps := make([]*types.DocVersionChunk, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk == nil || chunk.ChunkType != types.ChunkTypeText {
			continue
		}
		snaps = append(snaps, &types.DocVersionChunk{
			ID:         uuid.NewString(),
			TenantID:   tenantID,
			VersionID:  version.ID,
			ChunkID:    chunk.ID,
			ChunkIndex: chunk.ChunkIndex,
			Content:    chunk.Content,
			IsEnabled:  chunk.IsEnabled,
		})
	}
	version.ChunkCount = len(snaps)
	if err := s.repo.CreateDocVersion(ctx, version, snaps); err != nil {
		return nil, err
	}
	return version, nil
}

// CommitAgentContent swaps the document's chunk set and snapshots it as a new
// version in one transaction, marking engine sync pending.
func (s *documentVersionService) CommitAgentContent(
	ctx context.Context, req *types.AgentContentCommit,
) (*types.DocVersion, error) {
	version, err := s.nextVersion(ctx, req.TenantID, req.KnowledgeBaseID, req.KnowledgeID,
		req.SourceType, req.SourceID, req.Title, req.Description, req.ActorID)
	if err != nil {
		return nil, err
	}
	version.SessionID = req.Audit.SessionID
	version.MessageID = req.Audit.MessageID
	version.ToolName = req.Audit.ToolName
	version.PendingTaskID = req.Audit.PendingTaskID
	now := time.Now()
	payload := &types.DocContentReplaceTx{
		Version:               version,
		TenantID:              req.TenantID,
		KnowledgeID:           req.KnowledgeID,
		NewChunks:             req.NewChunks,
		MarkEngineSyncPending: req.MarkEngineSyncPending,
		Now:                   now,
	}
	if err := s.repo.ApplyDocContentReplace(ctx, payload); err != nil {
		return nil, err
	}
	if err := s.rebuildDocumentGraph(ctx, req.TenantID, req.KnowledgeBaseID, req.KnowledgeID); err != nil {
		logger.Warnf(ctx, "[doc-graph] rebuild after agent commit %s failed: %v", req.KnowledgeID, err)
	}
	return version, nil
}

func (s *documentVersionService) ListVersions(
	ctx context.Context, tenantID uint64, kbID, knowledgeID string,
) ([]*types.DocVersion, error) {
	if _, err := s.EnsureInitialVersion(ctx, tenantID, kbID, knowledgeID, ""); err != nil {
		return nil, err
	}
	versions, err := s.repo.ListDocVersions(ctx, tenantID, knowledgeID)
	if err != nil {
		return nil, err
	}
	for i, version := range versions {
		version.IsCurrent = i == 0
	}
	return versions, nil
}

// LatestVersion returns the current version head without creating a baseline.
// Citation binding runs on the answer path, where a snapshot write would be
// both surprising and expensive; documents that never had a version stay
// unlabelled until someone opens their version history.
func (s *documentVersionService) LatestVersion(
	ctx context.Context, tenantID uint64, knowledgeID string,
) (*types.DocVersion, error) {
	version, err := s.repo.GetLatestDocVersion(ctx, tenantID, knowledgeID)
	if err != nil {
		if errors.Is(err, repository.ErrDocVersionNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return version, nil
}

func (s *documentVersionService) GetVersion(
	ctx context.Context, tenantID uint64, kbID, knowledgeID, versionID string,
) (*types.DocVersion, []*types.DocVersionChunk, error) {
	if _, err := s.EnsureInitialVersion(ctx, tenantID, kbID, knowledgeID, ""); err != nil {
		return nil, nil, err
	}
	version, chunks, err := s.repo.GetDocVersion(ctx, tenantID, knowledgeID, versionID)
	if err != nil {
		return nil, nil, err
	}
	if latest, err := s.repo.GetLatestDocVersion(ctx, tenantID, knowledgeID); err == nil && latest != nil {
		version.IsCurrent = latest.ID == version.ID
	}
	return version, chunks, nil
}

func (s *documentVersionService) CompareVersions(
	ctx context.Context, tenantID uint64, kbID, knowledgeID, fromVersionID, toVersionID string,
) (*types.DocVersionCompareResponse, error) {
	from, fromChunks, err := s.GetVersion(ctx, tenantID, kbID, knowledgeID, fromVersionID)
	if err != nil {
		return nil, err
	}
	to, toChunks, err := s.GetVersion(ctx, tenantID, kbID, knowledgeID, toVersionID)
	if err != nil {
		return nil, err
	}
	return &types.DocVersionCompareResponse{
		From:         from,
		To:           to,
		FromChunks:   fromChunks,
		ToChunks:     toChunks,
		FromMarkdown: joinVersionChunksMarkdown(fromChunks),
		ToMarkdown:   joinVersionChunksMarkdown(toChunks),
	}, nil
}

func joinVersionChunksMarkdown(chunks []*types.DocVersionChunk) string {
	parts := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if text := strings.TrimSpace(chunk.Content); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func (s *documentVersionService) Rollback(
	ctx context.Context, tenantID uint64, kbID, knowledgeID, versionID, actorID, comment string,
) (*types.DocVersion, error) {
	target, snapshot, err := s.GetVersion(ctx, tenantID, kbID, knowledgeID, versionID)
	if err != nil {
		return nil, err
	}
	if target.IsCurrent {
		return nil, fmt.Errorf("当前版本无需回滚")
	}
	current, err := s.chunkRepo.ListChunksByKnowledgeID(ctx, tenantID, knowledgeID)
	if err != nil {
		return nil, err
	}
	currentByID := make(map[string]*types.Chunk, len(current))
	for _, chunk := range current {
		currentByID[chunk.ID] = chunk
	}
	now := time.Now()
	updates := make([]*types.Chunk, 0, len(snapshot))
	newChunks := make([]*types.Chunk, 0)
	revisions := make([]*types.ChunkRevision, 0)
	snapshotIDs := make(map[string]struct{}, len(snapshot))

	for _, snap := range snapshot {
		snapshotIDs[snap.ChunkID] = struct{}{}
		live := currentByID[snap.ChunkID]
		if live == nil {
			newChunks = append(newChunks, &types.Chunk{
				ID:              snap.ChunkID,
				TenantID:        tenantID,
				KnowledgeBaseID: kbID,
				KnowledgeID:     knowledgeID,
				Content:         snap.Content,
				SourceContent:   snap.Content,
				ChunkIndex:      snap.ChunkIndex,
				IsEnabled:       snap.IsEnabled,
				ChunkType:       types.ChunkTypeText,
				IndexStatus:     "processing",
				LastEditorID:    actorID,
				UpdatedAt:       now,
				CreatedAt:       now,
			})
			continue
		}
		if live.Content == snap.Content && live.IsEnabled == snap.IsEnabled {
			continue
		}
		revisions = append(revisions, &types.ChunkRevision{
			ID:              uuid.NewString(),
			TenantID:        live.TenantID,
			KnowledgeBaseID: live.KnowledgeBaseID,
			KnowledgeID:     live.KnowledgeID,
			ChunkID:         live.ID,
			Revision:        live.ContentRevision,
			Content:         live.Content,
			IsEnabled:       live.IsEnabled,
			EditorID:        live.LastEditorID,
			EditSource:      string(types.DocVersionSourceRollback),
			EditedAt:        live.UpdatedAt,
			CreatedAt:       now,
		})
		live.Content = snap.Content
		live.IsEnabled = snap.IsEnabled
		live.ContentRevision++
		live.LastEditorID = actorID
		live.UpdatedAt = now
		live.IndexStatus = "processing"
		updates = append(updates, live)
	}

	disable := make([]string, 0)
	for _, chunk := range current {
		if _, ok := snapshotIDs[chunk.ID]; ok {
			continue
		}
		disable = append(disable, chunk.ID)
	}

	version, err := s.nextVersion(ctx, tenantID, kbID, knowledgeID,
		types.DocVersionSourceRollback, target.ID,
		fmt.Sprintf("回滚至 %s", target.VersionLabel), comment, actorID)
	if err != nil {
		return nil, err
	}
	tx := &types.DocVersionRollbackTx{
		Version:               version,
		KnowledgeID:           knowledgeID,
		Chunks:                updates,
		NewChunks:             newChunks,
		Revisions:             revisions,
		DisableChunkIDs:       disable,
		MarkEngineSyncPending: true,
		Now:                   now,
	}
	if err := s.repo.ApplyDocVersionRollback(ctx, tx); err != nil {
		return nil, err
	}
	if err := s.rebuildDocumentGraph(ctx, tenantID, kbID, knowledgeID); err != nil {
		logger.Warnf(ctx, "[doc-graph] rebuild after rollback %s failed: %v", knowledgeID, err)
	}
	return version, nil
}

func (s *documentVersionService) CloneVersions(
	ctx context.Context, srcTenantID uint64, srcKB, srcKnowledge string,
	dstTenantID uint64, dstKB, dstKnowledge string,
) error {
	versions, err := s.repo.ListDocVersions(ctx, srcTenantID, srcKnowledge)
	if err != nil || len(versions) == 0 {
		return err
	}
	destChunks, err := s.chunkRepo.ListChunksByKnowledgeID(ctx, dstTenantID, dstKnowledge)
	if err != nil {
		return err
	}
	chunkByIndex := make(map[int]string, len(destChunks))
	for _, chunk := range destChunks {
		if chunk != nil {
			chunkByIndex[chunk.ChunkIndex] = chunk.ID
		}
	}
	generatedChunkIDs := make(map[string]string)
	refCache := make(map[string]string)
	rewrite := func(text string) string {
		if text == "" || s.assetService == nil {
			return text
		}
		for _, ref := range types.ScanResourceReferences(text) {
			next, ok := refCache[ref]
			if !ok {
				cloned, cloneErr := s.assetService.CloneResourceForKB(ctx, ref, dstKB, dstTenantID)
				if cloneErr != nil {
					logger.Warnf(ctx, "[clone] skip version asset %s: %v", ref, cloneErr)
					refCache[ref] = ref
					continue
				}
				refCache[ref] = cloned
				next = cloned
			}
			text = strings.ReplaceAll(text, ref, next)
		}
		return text
	}
	// ListDocVersions is newest-first; write oldest-first so labels stay stable.
	clonedVersions := make([]*types.DocVersion, 0, len(versions))
	clonedChunks := make(map[string][]*types.DocVersionChunk, len(versions))
	for i := len(versions) - 1; i >= 0; i-- {
		source := versions[i]
		_, sourceChunks, err := s.repo.GetDocVersion(ctx, srcTenantID, srcKnowledge, source.ID)
		if err != nil {
			return err
		}
		seq := len(versions) - 1 - i
		version := &types.DocVersion{
			ID:              uuid.NewString(),
			TenantID:        dstTenantID,
			KnowledgeBaseID: dstKB,
			KnowledgeID:     dstKnowledge,
			VersionSeq:      seq,
			VersionLabel:    versionLabel(seq),
			SourceType:      string(types.DocVersionSourceClone),
			Title:           source.Title,
			Description:     source.Description,
			CreatedBy:       source.CreatedBy,
			CreatedAt:       source.CreatedAt,
		}
		snaps := make([]*types.DocVersionChunk, 0, len(sourceChunks))
		for _, chunk := range sourceChunks {
			if chunk == nil {
				continue
			}
			content := rewrite(chunk.Content)
			chunkID := chunkByIndex[chunk.ChunkIndex]
			if chunkID == "" {
				chunkID = generatedChunkIDs[chunk.ChunkID]
				if chunkID == "" {
					chunkID = uuid.NewString()
					generatedChunkIDs[chunk.ChunkID] = chunkID
				}
			}
			snaps = append(snaps, &types.DocVersionChunk{
				ID:         uuid.NewString(),
				TenantID:   dstTenantID,
				VersionID:  version.ID,
				ChunkID:    chunkID,
				ChunkIndex: chunk.ChunkIndex,
				Content:    content,
				IsEnabled:  chunk.IsEnabled,
			})
		}
		version.ChunkCount = len(snaps)
		clonedVersions = append(clonedVersions, version)
		clonedChunks[version.ID] = snaps
	}
	return s.repo.CreateDocVersionsBatch(ctx, clonedVersions, clonedChunks)
}

func (s *documentVersionService) RebuildDocumentGraph(
	ctx context.Context, tenantID uint64, kbID, knowledgeID string,
) error {
	return s.rebuildDocumentGraph(ctx, tenantID, kbID, knowledgeID)
}

func (s *documentVersionService) RecordManualEdit(
	ctx context.Context, tenantID uint64, kbID, knowledgeID, actorID string,
) error {
	_, err := s.CreateVersion(ctx, tenantID, kbID, knowledgeID,
		types.DocVersionSourceManualEdit, "", "手动编辑", "", actorID)
	if err != nil {
		return err
	}
	if err := s.rebuildDocumentGraph(ctx, tenantID, kbID, knowledgeID); err != nil {
		logger.Warnf(ctx, "[doc-graph] rebuild after manual edit %s failed: %v", knowledgeID, err)
	}
	return nil
}
