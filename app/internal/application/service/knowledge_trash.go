package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"gaze/internal/application/access"
	"gaze/internal/application/service/retriever"
	werrors "gaze/internal/errors"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/hibiken/asynq"
)

// CommitAgentMarkdown replaces a document's full markdown, re-chunks it and
// snapshots an audited version (used by confirmed L2/L3 plans and revert).
func (s *knowledgeService) CommitAgentMarkdown(
	ctx context.Context, req *types.AgentMarkdownCommitRequest,
) (*types.DocVersion, error) {
	if req == nil || strings.TrimSpace(req.KnowledgeID) == "" {
		return nil, werrors.NewValidationError("缺少 knowledge_id")
	}
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return nil, err
	}
	knowledge, kb, err := loadKnowledgeWrite(ctx, s.repo, s.kbService, req.KnowledgeID)
	if err != nil {
		return nil, err
	}
	if kb.Type == types.KnowledgeBaseTypeFAQ || knowledge.Type == types.KnowledgeTypeFAQ {
		return nil, werrors.NewValidationError("FAQ 知识库不支持文档编辑")
	}
	markdown := strings.TrimSpace(strings.ReplaceAll(req.Markdown, "\r\n", "\n")) + "\n"
	if markdown == "\n" {
		return nil, werrors.NewValidationError("文档内容不能为空")
	}
	if len([]rune(markdown)) > manualContentMaxLength {
		return nil, werrors.NewValidationError(fmt.Sprintf("文档超过长度限制（最多%d个字符）", manualContentMaxLength))
	}
	if expected := strings.TrimSpace(req.ExpectedVersionID); expected != "" {
		latest, _ := s.docVersions.LatestVersion(ctx, tenantID, knowledge.ID)
		if latest == nil || latest.ID != expected {
			label := "无"
			if latest != nil {
				label = latest.VersionLabel
			}
			return nil, werrors.NewValidationError(fmt.Sprintf("文档已被修改，当前版本 %s，请重新预览", label))
		}
	}
	parsed, parents := splitAgentMarkdown(kb, knowledge, markdown)
	if err := validateContentImageCount(markdown); err != nil {
		return nil, err
	}
	now := time.Now()
	rows, _ := buildChunkRowsFromParsed(knowledge, parsed, parents, nil, now)
	sourceType := req.SourceType
	if sourceType == "" {
		sourceType = types.DocVersionSourceAgentEdit
	}
	version, err := s.docVersions.CommitAgentContent(ctx, &types.AgentContentCommit{
		TenantID:        tenantID,
		KnowledgeBaseID: knowledge.KnowledgeBaseID,
		KnowledgeID:     knowledge.ID,
		ActorID:         req.ActorID,
		SourceType:      sourceType,
		SourceID:        req.SessionID,
		Title:           req.Title,
		Description:     req.Description,
		Audit: types.DocVersionAudit{
			SessionID:     optionalString(req.SessionID),
			MessageID:     optionalString(req.MessageID),
			ToolName:      optionalString(req.ToolName),
			PendingTaskID: optionalString(req.PendingTaskID),
		},
		NewChunks:             rows,
		MarkEngineSyncPending: true,
	})
	if err != nil {
		return nil, err
	}
	s.publishKnowledgeChange(ctx, tenantID, knowledge.ID)
	s.enqueueQuestionRegenerationAfterEdit(ctx, kb, knowledge)
	return version, nil
}

// deleteKnowledgeGraph removes graph nodes, edges and their card documents.
func (s *knowledgeService) deleteKnowledgeGraph(ctx context.Context, tenantID uint64, knowledgeID string) {
	if s.graphRepo == nil {
		return
	}
	nodeIDs, err := s.graphRepo.DeleteByKnowledge(ctx, tenantID, knowledgeID)
	if err != nil {
		logger.Warnf(ctx, "delete graph %s failed: %v", knowledgeID, err)
		return
	}
	if s.ragEngine != nil {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 4)
		for _, nodeID := range nodeIDs {
			nodeID := nodeID
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				s.deleteFromEngine(ctx, types.CardDocumentID(nodeID))
			}()
		}
		wg.Wait()
	}
}

// TrashDocuments moves documents to the recycle bin: soft-delete the row and
// drop engine/vector entries, but keep chunks, files and tags so restore can
// rebuild without the original upload.
func (s *knowledgeService) TrashDocuments(ctx context.Context, knowledgeIDs []string) ([]string, error) {
	ids := wsUniqueStrings(knowledgeIDs)
	if len(ids) == 0 {
		return nil, werrors.NewValidationError("请选择要删除的文档")
	}
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return nil, err
	}
	knowledgeList, err := loadKnowledgeWriteBatch(ctx, s.repo, s.kbService, ids)
	if err != nil {
		return nil, err
	}
	for _, knowledge := range knowledgeList {
		s.deleteFromEngine(ctx, knowledge.ID)
		s.deleteKnowledgeGraph(ctx, tenantID, knowledge.ID)
	}
	s.removeKnowledgeFromVectorIndex(ctx, knowledgeList)
	if err := s.repo.DeleteKnowledgeList(ctx, tenantID, ids); err != nil {
		return nil, err
	}
	logger.Infof(ctx, "Trashed %d knowledge documents", len(ids))
	return ids, nil
}

// ProcessKnowledgeListTrash handles Asynq bulk move-to-trash tasks. Retries
// skip rows that are already trashed or gone, so a partially completed run
// only finishes the remainder.
func (s *knowledgeService) ProcessKnowledgeListTrash(ctx context.Context, t *asynq.Task) error {
	var payload types.KnowledgeListTrashPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		logger.Errorf(ctx, "Failed to unmarshal knowledge list trash payload: %v", err)
		return err
	}
	ctx = payload.Initiator.Apply(ctx)
	if payload.TenantID == 0 {
		return fmt.Errorf("invalid trash task tenant: %w", asynq.SkipRetry)
	}
	ids, err := writeResourceIDs(payload.KnowledgeIDs)
	if err != nil {
		return fmt.Errorf("invalid trash task IDs: %w", asynq.SkipRetry)
	}
	if len(ids) == 0 {
		return nil
	}
	if payload.KnowledgeBaseID == "" {
		return fmt.Errorf("trash task missing knowledge base: %w", asynq.SkipRetry)
	}
	ctx = types.WithExecutionTenant(ctx, payload.TenantID)
	if s.tenantRepo != nil {
		if tenant, terr := s.tenantRepo.GetTenantByID(ctx, payload.TenantID); terr == nil && tenant != nil {
			ctx = context.WithValue(ctx, types.TenantInfoContextKey, tenant)
		}
	}
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, payload.KnowledgeBaseID)
	if err != nil {
		return err
	}
	if kb == nil || kb.ID != payload.KnowledgeBaseID || kb.TenantID != payload.TenantID {
		return fmt.Errorf("trash task KB binding changed: %w", asynq.SkipRetry)
	}
	ctx, err = access.WithKBTaskWrite(ctx, kb, payload.TenantID)
	if err != nil {
		return fmt.Errorf("trash task KB does not belong to its tenant: %w", asynq.SkipRetry)
	}
	const batchSize = 100
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		rows, err := s.repo.GetKnowledgeBatch(ctx, payload.TenantID, ids[start:end])
		if err != nil {
			return err
		}
		active := make([]string, 0, len(rows))
		for _, row := range rows {
			if row == nil || row.TenantID != payload.TenantID || row.KnowledgeBaseID != payload.KnowledgeBaseID {
				continue
			}
			active = append(active, row.ID)
		}
		if len(active) == 0 {
			continue
		}
		if _, err := s.TrashDocuments(ctx, active); err != nil {
			return err
		}
	}
	return nil
}

// RestoreDocuments clears the trash flag and re-enqueues processing so chunks
// and the RAG engine entry are rebuilt from the preserved source.
func (s *knowledgeService) RestoreDocuments(ctx context.Context, knowledgeIDs []string) ([]string, error) {
	ids := wsUniqueStrings(knowledgeIDs)
	if len(ids) == 0 {
		return nil, werrors.NewValidationError("请选择要恢复的文档")
	}
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return nil, err
	}
	restored := make([]string, 0, len(ids))
	restoredDocs := make([]*types.Knowledge, 0, len(ids))
	chunkDocs := make([]*types.Knowledge, 0, len(ids))
	for _, id := range ids {
		row, err := s.repo.GetKnowledgeUnscoped(ctx, tenantID, id)
		if err != nil || row == nil {
			return restored, werrors.NewNotFoundError("文档不存在：" + id)
		}
		if !row.DeletedAt.Valid {
			continue
		}
		if err := s.repo.RestoreKnowledge(ctx, tenantID, id); err != nil {
			return restored, err
		}
		restored = append(restored, id)
		restoredDocs = append(restoredDocs, row)
		if row.ParseStatus == types.ParseStatusCompleted {
			chunks, chunkErr := s.chunkRepo.ListChunksByKnowledgeID(ctx, tenantID, id)
			if chunkErr == nil && len(chunks) > 0 {
				chunkDocs = append(chunkDocs, row)
				continue
			}
		}
		if _, err := s.ReparseKnowledge(ctx, id, nil); err != nil {
			logger.Warnf(ctx, "restore knowledge %s reparse enqueue failed: %v", id, err)
		}
	}
	// Reindexing and graph rebuilds are best-effort and can sit behind slow
	// embedding/card pushes. Run them after the response so restore stays fast;
	// the sibling sweep also restores edges other documents point at the
	// restored ones.
	if len(restoredDocs) > 0 {
		docs := append([]*types.Knowledge(nil), restoredDocs...)
		chunkRestored := append([]*types.Knowledge(nil), chunkDocs...)
		go func() {
			graphCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
			defer cancel()
			for _, doc := range chunkRestored {
				if err := s.reindexRestoredDocument(graphCtx, doc); err != nil {
					logger.Warnf(graphCtx, "restore reindex %s failed: %v", doc.ID, err)
				}
			}
			if s.docVersions != nil {
				s.rebuildRestoredGraphs(graphCtx, tenantID, docs)
			}
		}()
	}
	return restored, nil
}

// reindexRestoredDocument rebuilds the vector index and RAG engine entry from
// the chunks preserved during trash. If the vector rebuild fails, fall back to
// a full reparse so the document cannot stay half-indexed silently.
func (s *knowledgeService) reindexRestoredDocument(ctx context.Context, doc *types.Knowledge) error {
	if doc == nil {
		return nil
	}
	chunks, err := s.chunkRepo.ListChunksByKnowledgeID(ctx, doc.TenantID, doc.ID)
	if err != nil {
		return err
	}
	if s.retrieveEngine != nil && len(chunks) > 0 {
		if err := s.updateChunkVector(ctx, doc.KnowledgeBaseID, chunks); err != nil {
			logger.Warnf(ctx, "restore vector rebuild %s failed, falling back to reparse: %v", doc.ID, err)
			if _, reErr := s.ReparseKnowledge(ctx, doc.ID, nil); reErr != nil {
				logger.Warnf(ctx, "restore fallback reparse %s failed: %v", doc.ID, reErr)
			}
			return err
		}
	}
	if s.engineSync != nil {
		s.engineSync.PublishKnowledgeChange(ctx, doc.TenantID, doc.ID)
	}
	return nil
}

// rebuildRestoredGraphs rebuilds the restored documents' own graphs, then
// sweeps completed document-type siblings so references pointing at a restored
// document reappear without waiting for their next content rebuild. A whole-KB
// sweep would replace code_file nodes of synced code files with doc nodes and
// break code recall, so code files and FAQ entries are skipped.
func (s *knowledgeService) rebuildRestoredGraphs(
	ctx context.Context, tenantID uint64, restoredDocs []*types.Knowledge,
) {
	restoredByKB := make(map[string]map[string]struct{})
	for _, doc := range restoredDocs {
		if doc == nil || doc.Type == types.KnowledgeTypeCode || doc.Type == types.KnowledgeTypeFAQ {
			continue
		}
		if err := s.docVersions.RebuildDocumentGraph(ctx, tenantID, doc.KnowledgeBaseID, doc.ID); err != nil {
			logger.Warnf(ctx, "restore graph %s failed: %v", doc.ID, err)
			continue
		}
		ids := restoredByKB[doc.KnowledgeBaseID]
		if ids == nil {
			ids = make(map[string]struct{})
			restoredByKB[doc.KnowledgeBaseID] = ids
		}
		ids[doc.ID] = struct{}{}
	}
	for kbID, restoredSet := range restoredByKB {
		s.rebuildSiblingDocumentGraphs(ctx, tenantID, kbID, restoredSet)
	}
}

// rebuildSiblingDocumentGraphs rebuilds the graphs of other completed
// documents in a KB so references pointing at a restored document reappear
// immediately instead of waiting for their next content rebuild. Code files
// use file nodes and in-flight documents have no stable chunks, so both are
// skipped; a disabled graph KB is left untouched.
func (s *knowledgeService) rebuildSiblingDocumentGraphs(
	ctx context.Context, tenantID uint64, kbID string, restored map[string]struct{},
) {
	if s.docVersions == nil || kbID == "" {
		return
	}
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil || kb == nil || !kb.GraphEnabled {
		return
	}
	docs, err := s.repo.ListKnowledgeByKnowledgeBaseID(ctx, tenantID, kbID)
	if err != nil {
		logger.Warnf(ctx, "[restore] list sibling documents for %s failed: %v", kbID, err)
		return
	}
	rebuilt := 0
	for _, doc := range docs {
		if doc == nil || doc.ParseStatus != types.ParseStatusCompleted {
			continue
		}
		if _, skip := restored[doc.ID]; skip {
			continue
		}
		if doc.Type == types.KnowledgeTypeCode || doc.Type == types.KnowledgeTypeFAQ {
			continue
		}
		if err := s.docVersions.RebuildDocumentGraph(ctx, tenantID, kbID, doc.ID); err != nil {
			logger.Warnf(ctx, "[restore] rebuild sibling graph %s failed: %v", doc.ID, err)
			continue
		}
		rebuilt++
	}
	logger.Infof(ctx, "[restore] rebuilt %d sibling document graphs in kb %s", rebuilt, kbID)
}

// PurgeDocuments permanently removes trashed documents and their resources.
// Version snapshots are kept as an audit trail; drafts, open pending tasks and
// lineage rows that reference the purged documents are cleaned up here.
func (s *knowledgeService) PurgeDocuments(ctx context.Context, knowledgeIDs []string) (int, error) {
	ids := wsUniqueStrings(knowledgeIDs)
	if len(ids) == 0 {
		return 0, nil
	}
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return 0, err
	}
	purged := 0
	purgedIDs := make([]string, 0, len(ids))
	var removedStorage int64
	for _, id := range ids {
		row, err := s.repo.GetKnowledgeUnscoped(ctx, tenantID, id)
		if err != nil || row == nil {
			continue
		}
		if row.DeletedAt.Valid != true {
			return purged, werrors.NewValidationError("仅回收站中的文档可以彻底删除：" + id)
		}
		if kb, kbErr := s.kbService.GetKnowledgeBaseByID(ctx, row.KnowledgeBaseID); kbErr == nil && kb != nil {
			if row.FilePath != "" {
				if fileSvc := s.resolveFileService(ctx, kb); fileSvc != nil {
					if err := fileSvc.DeleteFile(ctx, row.FilePath); err != nil {
						logger.Warnf(ctx, "purge knowledge %s file delete failed: %v", id, err)
					}
				}
			}
		}
		if err := s.chunkRepo.DeleteChunksByKnowledgeID(ctx, tenantID, id); err != nil {
			logger.Warnf(ctx, "purge knowledge %s chunk delete failed: %v", id, err)
		}
		s.deleteKnowledgeGraph(ctx, tenantID, id)
		if err := s.repo.DeleteKnowledgeTagRelations(ctx, id); err != nil {
			logger.Warnf(ctx, "purge knowledge %s tag delete failed: %v", id, err)
		}
		if err := s.repo.HardDeleteKnowledge(ctx, tenantID, id); err != nil {
			return purged, err
		}
		purged++
		purgedIDs = append(purgedIDs, id)
		removedStorage += row.StorageSize
	}
	if len(purgedIDs) > 0 {
		s.cleanupPurgedAuxRecords(ctx, tenantID, purgedIDs)
	}
	if removedStorage > 0 && s.tenantRepo != nil {
		if err := s.tenantRepo.AdjustStorageUsed(ctx, tenantID, -removedStorage); err != nil {
			logger.Warnf(ctx, "purge adjust storage failed: %v", err)
		}
	}
	return purged, nil
}

// cleanupPurgedAuxRecords releases data tied to documents that no longer have
// a row: owner drafts, open confirmation tasks targeting them, and split/merge
// lineage rows. Image asset claims are released by the daily reconciliation
// once the knowledge row is missing.
func (s *knowledgeService) cleanupPurgedAuxRecords(ctx context.Context, tenantID uint64, knowledgeIDs []string) {
	cleanupPurgedKnowledgeAux(ctx, tenantID, knowledgeIDs, s.draftRepo, s.pendingRepo)
}

func cleanupPurgedKnowledgeAux(
	ctx context.Context,
	tenantID uint64,
	knowledgeIDs []string,
	draftRepo interfaces.DocumentDraftRepository,
	pendingRepo interfaces.AgentPendingRepository,
) {
	if len(knowledgeIDs) == 0 {
		return
	}
	if draftRepo != nil {
		if err := draftRepo.DeleteByKnowledgeIDs(ctx, tenantID, knowledgeIDs); err != nil {
			logger.Warnf(ctx, "purge delete drafts failed: %v", err)
		}
	}
	if pendingRepo != nil {
		if _, err := pendingRepo.FailOpenByKnowledge(
			ctx, tenantID, knowledgeIDs, "目标文档已彻底删除", time.Now(),
		); err != nil {
			logger.Warnf(ctx, "purge fail open pending tasks failed: %v", err)
		}
		if err := pendingRepo.DeleteLineageByKnowledge(ctx, tenantID, knowledgeIDs); err != nil {
			logger.Warnf(ctx, "purge delete lineage rows failed: %v", err)
		}
	}
}

// ListTrash returns recycle-bin rows with their purge deadline.
func (s *knowledgeService) ListTrash(
	ctx context.Context, kbID, keyword string, page *types.Pagination,
) (*types.KnowledgeTrashList, error) {
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return nil, err
	}
	if page == nil || page.GetPageSize() <= 0 {
		page = &types.Pagination{Page: 1, PageSize: 20}
	}
	rows, total, err := s.repo.ListTrashedKnowledge(ctx, tenantID, kbID, keyword, page)
	if err != nil {
		return nil, err
	}
	items := make([]types.KnowledgeTrashItem, 0, len(rows))
	for _, row := range rows {
		deletedAt := row.DeletedAt.Time
		items = append(items, types.KnowledgeTrashItem{
			ID:              row.ID,
			Title:           row.Title,
			FileName:        row.FileName,
			KnowledgeBaseID: row.KnowledgeBaseID,
			FileType:        row.FileType,
			DeletedAt:       deletedAt,
			PurgeAfter:      deletedAt.AddDate(0, 0, types.KnowledgeTrashKeepDays),
			Size:            row.StorageSize,
		})
	}
	return &types.KnowledgeTrashList{Total: total, Items: items}, nil
}

// PurgeTrashExpired permanently removes trash older than keepDays. It scans
// every page of the trash listing so an old row sitting behind newer entries is
// still found.
func (s *knowledgeService) PurgeTrashExpired(ctx context.Context, keepDays int) (int, error) {
	if keepDays <= 0 {
		keepDays = types.KnowledgeTrashKeepDays
	}
	tenantID, err := writeExecutionTenant(ctx)
	if err != nil {
		return 0, err
	}
	const pageSize = 200
	cutoff := time.Now().AddDate(0, 0, -keepDays)
	ids := make([]string, 0)
	for page := 1; ; page++ {
		rows, total, err := s.repo.ListTrashedKnowledge(
			ctx, tenantID, "", "", &types.Pagination{Page: page, PageSize: pageSize},
		)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			if row.DeletedAt.Valid && row.DeletedAt.Time.Before(cutoff) {
				ids = append(ids, row.ID)
			}
		}
		if len(rows) == 0 || page*pageSize >= int(total) {
			break
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	return s.PurgeDocuments(ctx, ids)
}

// removeKnowledgeFromVectorIndex is best-effort: trash must not block on
// embedding store availability because the row is hidden app-side anyway.
func (s *knowledgeService) removeKnowledgeFromVectorIndex(ctx context.Context, knowledgeList []*types.Knowledge) {
	tenantInfo, _ := types.TenantInfoFromContext(ctx)
	if tenantInfo == nil {
		return
	}
	for _, knowledge := range knowledgeList {
		if strings.TrimSpace(knowledge.EmbeddingModelID) == "" {
			continue
		}
		kb, err := s.kbService.GetKnowledgeBaseByID(ctx, knowledge.KnowledgeBaseID)
		if err != nil || kb == nil || !kb.NeedsEmbeddingModel() {
			continue
		}
		embeddingModel, err := s.modelService.GetEmbeddingModel(ctx, kb.EmbeddingModelID)
		if err != nil {
			continue
		}
		engine, err := retriever.CreateRetrieveEngineForKB(ctx, s.retrieveEngine, s.ownership, tenantInfo.ID, kb.VectorStoreID)
		if err != nil {
			continue
		}
		if err := engine.DeleteByKnowledgeIDList(ctx, []string{knowledge.ID}, embeddingModel.GetDimensions(), knowledge.Type); err != nil {
			logger.Warnf(ctx, "trash knowledge %s vector cleanup failed: %v", knowledge.ID, err)
		}
	}
}
