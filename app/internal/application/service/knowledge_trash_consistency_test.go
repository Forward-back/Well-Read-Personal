package service

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/application/repository"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type trashTestKBService struct {
	interfaces.KnowledgeBaseService
	kbs map[string]*types.KnowledgeBase
}

func (s *trashTestKBService) GetKnowledgeBaseByID(_ context.Context, id string) (*types.KnowledgeBase, error) {
	return s.kbs[id], nil
}

type trashTestTenantRepo struct {
	interfaces.TenantRepository
	adjusted int64
}

func (r *trashTestTenantRepo) AdjustStorageUsed(_ context.Context, _ uint64, delta int64) error {
	r.adjusted += delta
	return nil
}

func newTrashTestDB(t *testing.T, models ...interface{}) *gorm.DB {
	t.Helper()
	dsn := "file:" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func addTrashAuxTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS doc_drafts (
			id VARCHAR(36) PRIMARY KEY, tenant_id INTEGER NOT NULL, user_id VARCHAR(512) NOT NULL DEFAULT '',
			knowledge_id VARCHAR(36) NOT NULL, base_version_id VARCHAR(36) NOT NULL DEFAULT '',
			content TEXT NOT NULL DEFAULT '', conflict_content TEXT NOT NULL DEFAULT '',
			conflict_base_version_id VARCHAR(36) NOT NULL DEFAULT '', conflict_version_id VARCHAR(36) NOT NULL DEFAULT '',
			conflict_created_at TIMESTAMP, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS agent_pending_tasks (
			id VARCHAR(36) PRIMARY KEY, tenant_id INTEGER NOT NULL, user_id VARCHAR(512) NOT NULL DEFAULT '',
			session_id VARCHAR(36) NOT NULL DEFAULT '', message_id VARCHAR(36) NOT NULL DEFAULT '',
			tool_call_id VARCHAR(36) NOT NULL DEFAULT '', tool_name VARCHAR(64) NOT NULL, risk_level VARCHAR(8) NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'pending', target_knowledge_ids TEXT NOT NULL DEFAULT '[]',
			dry_run TEXT NOT NULL DEFAULT '{}', base_version_id VARCHAR(36) NOT NULL DEFAULT '',
			token_hash VARCHAR(64) NOT NULL DEFAULT '', token_expires_at TIMESTAMP, token_consumed_at TIMESTAMP,
			confirm_comment TEXT NOT NULL DEFAULT '', applied_version_ids TEXT NOT NULL DEFAULT '[]',
			resolve_draft_knowledge_id VARCHAR(36) NOT NULL DEFAULT '', plan_id VARCHAR(36) NOT NULL DEFAULT '',
			plan_step_indexes TEXT NOT NULL DEFAULT '[]', error TEXT NOT NULL DEFAULT '',
			expires_at TIMESTAMP NOT NULL, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS doc_lineage (
			id VARCHAR(36) PRIMARY KEY, tenant_id INTEGER NOT NULL, src_knowledge_id VARCHAR(36) NOT NULL,
			src_version_id VARCHAR(36) NOT NULL DEFAULT '', dst_knowledge_id VARCHAR(36) NOT NULL,
			dst_version_id VARCHAR(36) NOT NULL DEFAULT '', relation VARCHAR(24) NOT NULL,
			pending_task_id VARCHAR(36) NOT NULL DEFAULT '', created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`,
	}
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("create aux table: %v", err)
		}
	}
}

func seedTrashedKnowledge(t *testing.T, db *gorm.DB, id string, deletedAt time.Time, storage int64) {
	t.Helper()
	ctx := context.Background()
	if err := repository.NewKnowledgeRepository(db).CreateKnowledge(ctx, &types.Knowledge{
		ID: id, TenantID: 7, KnowledgeBaseID: "kb-1", Title: id, FileName: id + ".md",
		FileType: "md", Type: types.KnowledgeTypeManual, ParseStatus: types.ParseStatusCompleted,
		EnableStatus: "enabled", StorageSize: storage, CreatedAt: deletedAt, UpdatedAt: deletedAt,
	}); err != nil {
		t.Fatalf("seed knowledge %s: %v", id, err)
	}
	if err := db.Unscoped().Model(&types.Knowledge{}).
		Where("id = ?", id).Update("deleted_at", deletedAt).Error; err != nil {
		t.Fatalf("set deleted_at: %v", err)
	}
}

func TestPurgeDocumentsCleansAuxRecordsAndStorage(t *testing.T) {
	db := newTrashTestDB(t, &types.Knowledge{}, &types.Chunk{}, &types.KnowledgeTagRelation{})
	addTrashAuxTables(t, db)
	ctx := types.WithExecutionTenant(context.Background(), 7)
	kbRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	draftRepo := repository.NewDocumentDraftRepository(db)
	pendingRepo := repository.NewAgentPendingRepository(db)
	tenantRepo := &trashTestTenantRepo{}

	old := time.Now().AddDate(0, 0, -2)
	seedTrashedKnowledge(t, db, "doc-purge", old, 4096)

	if _, err := draftRepo.Upsert(ctx, &types.DocDraft{
		ID: "draft-1", TenantID: 7, UserID: "u1", KnowledgeID: "doc-purge", Content: "draft",
	}); err != nil {
		t.Fatalf("seed draft: %v", err)
	}
	targets, _ := json.Marshal([]string{"doc-purge"})
	task := &types.AgentPendingTask{
		ID: "pending-1", TenantID: 7, ToolName: "delete_document", RiskLevel: types.AgentRiskL3,
		Status: types.AgentPendingStatusPending, TargetKnowledgeIDs: targets,
		DryRun: types.JSON(`{}`), AppliedVersionIDs: types.JSON(`[]`),
		PlanStepIndexes: types.JSON(`[]`), ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := pendingRepo.Create(ctx, task); err != nil {
		t.Fatalf("seed pending: %v", err)
	}
	if err := pendingRepo.CreateLineage(ctx, []*types.DocLineage{{
		ID: "lin-1", TenantID: 7, SrcKnowledgeID: "doc-purge", DstKnowledgeID: "doc-other",
		Relation: types.DocLineageMergedFrom,
	}}); err != nil {
		t.Fatalf("seed lineage: %v", err)
	}

	svc := &knowledgeService{
		repo:        kbRepo,
		chunkRepo:   chunkRepo,
		draftRepo:   draftRepo,
		pendingRepo: pendingRepo,
		tenantRepo:  tenantRepo,
		kbService:   &trashTestKBService{kbs: map[string]*types.KnowledgeBase{"kb-1": {ID: "kb-1", TenantID: 7}}},
	}
	purged, err := svc.PurgeDocuments(ctx, []string{"doc-purge"})
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if purged != 1 {
		t.Fatalf("purged = %d, want 1", purged)
	}
	if row, _ := kbRepo.GetKnowledgeUnscoped(ctx, 7, "doc-purge"); row != nil {
		t.Fatal("knowledge row should be hard deleted")
	}
	if _, err := draftRepo.Get(ctx, 7, "u1", "doc-purge"); err == nil {
		t.Fatal("draft should be removed with the purged document")
	}
	updated, err := pendingRepo.Get(ctx, 7, "pending-1")
	if err != nil || updated == nil || updated.Status != types.AgentPendingStatusFailed {
		t.Fatalf("pending should be failed, got %+v, %v", updated, err)
	}
	var lineageCount int64
	if err := db.Model(&types.DocLineage{}).Where("id = ?", "lin-1").Count(&lineageCount).Error; err != nil || lineageCount != 0 {
		t.Fatalf("lineage rows = %d, err = %v", lineageCount, err)
	}
	if tenantRepo.adjusted != -4096 {
		t.Fatalf("storage adjusted = %d, want -4096", tenantRepo.adjusted)
	}
}

func TestPurgeTrashExpiredFindsEntriesBeyondFirstPage(t *testing.T) {
	db := newTrashTestDB(t, &types.Knowledge{}, &types.Chunk{}, &types.KnowledgeTagRelation{})
	addTrashAuxTables(t, db)
	ctx := types.WithExecutionTenant(context.Background(), 7)
	kbRepo := repository.NewKnowledgeRepository(db)
	tenantRepo := &trashTestTenantRepo{}

	oldest := time.Now().AddDate(0, 0, -40)
	seedTrashedKnowledge(t, db, "doc-old", oldest, 0)
	recent := time.Now().AddDate(0, 0, -1)
	for i := 0; i < 205; i++ {
		seedTrashedKnowledge(t, db, fmt.Sprintf("doc-new-%03d", i), recent, 0)
	}

	svc := &knowledgeService{
		repo:        kbRepo,
		chunkRepo:   repository.NewChunkRepository(db),
		tenantRepo:  tenantRepo,
		pendingRepo: repository.NewAgentPendingRepository(db),
		kbService:   &trashTestKBService{kbs: map[string]*types.KnowledgeBase{"kb-1": {ID: "kb-1", TenantID: 7}}},
	}
	purged, err := svc.PurgeTrashExpired(ctx, 30)
	if err != nil {
		t.Fatalf("purge expired: %v", err)
	}
	if purged != 1 {
		t.Fatalf("purged = %d, want 1", purged)
	}
	if row, _ := kbRepo.GetKnowledgeUnscoped(ctx, 7, "doc-old"); row != nil {
		t.Fatal("expired row behind newer trash entries should be purged")
	}
}

func TestProcessKnowledgeListTrashWorkerGrantsKBWrite(t *testing.T) {
	db := newTrashTestDB(t, &types.Knowledge{}, &types.Chunk{})
	kbRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 7}
	for _, id := range []string{"doc-active-1", "doc-active-2"} {
		if err := kbRepo.CreateKnowledge(context.Background(), &types.Knowledge{
			ID: id, TenantID: 7, KnowledgeBaseID: kb.ID, Title: id, FileName: id + ".md",
			FileType: "md", Type: types.KnowledgeTypeManual, ParseStatus: types.ParseStatusCompleted,
			EnableStatus: "enabled", CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}); err != nil {
			t.Fatalf("seed active %s: %v", id, err)
		}
	}
	svc := &knowledgeService{
		repo:      kbRepo,
		chunkRepo: chunkRepo,
		kbService: &trashTestKBService{kbs: map[string]*types.KnowledgeBase{kb.ID: kb}},
	}
	payload, _ := json.Marshal(types.KnowledgeListTrashPayload{
		TenantID: 7, KnowledgeBaseID: kb.ID, KnowledgeIDs: []string{"doc-active-1", "doc-active-2"},
	})
	if err := svc.ProcessKnowledgeListTrash(context.Background(), asynq.NewTask(types.TypeKnowledgeListTrash, payload)); err != nil {
		t.Fatalf("process list trash: %v", err)
	}
	for _, id := range []string{"doc-active-1", "doc-active-2"} {
		row, err := kbRepo.GetKnowledgeUnscoped(context.Background(), 7, id)
		if err != nil || row == nil || !row.DeletedAt.Valid {
			t.Fatalf("row %s should be trashed, got %+v, %v", id, row, err)
		}
	}
}

func TestRestoreDocumentsKeepsCompletedChunksWithoutReparse(t *testing.T) {
	db := newTrashTestDB(t, &types.Knowledge{}, &types.Chunk{})
	ctx := types.WithExecutionTenant(context.Background(), 7)
	kbRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	deletedAt := time.Now().Add(-time.Hour)
	seedTrashedKnowledge(t, db, "doc-restore", deletedAt, 0)
	if err := chunkRepo.CreateChunks(ctx, []*types.Chunk{{
		ID: "chunk-1", TenantID: 7, KnowledgeBaseID: "kb-1", KnowledgeID: "doc-restore",
		Content: "body", ChunkIndex: 0, ChunkType: types.ChunkTypeText, IsEnabled: true,
	}}); err != nil {
		t.Fatalf("seed chunk: %v", err)
	}

	svc := &knowledgeService{
		repo:       kbRepo,
		chunkRepo:  chunkRepo,
		tenantRepo: &trashTestTenantRepo{},
		kbService:  &trashTestKBService{kbs: map[string]*types.KnowledgeBase{"kb-1": {ID: "kb-1", TenantID: 7}}},
	}
	restored, err := svc.RestoreDocuments(ctx, []string{"doc-restore"})
	if err != nil || len(restored) != 1 {
		t.Fatalf("restore = %v, %v", restored, err)
	}
	row, err := kbRepo.GetKnowledgeUnscoped(ctx, 7, "doc-restore")
	if err != nil || row == nil || row.DeletedAt.Valid {
		t.Fatalf("row should be restored: %+v, %v", row, err)
	}
	if row.ParseStatus != types.ParseStatusCompleted {
		t.Fatalf("parse_status = %q, want completed (chunk restore must not schedule reparse)", row.ParseStatus)
	}
	chunks, err := chunkRepo.ListChunksByKnowledgeID(ctx, 7, "doc-restore")
	if err != nil || len(chunks) != 1 || chunks[0].ID != "chunk-1" {
		t.Fatalf("chunks should stay untouched: %+v, %v", chunks, err)
	}
}
