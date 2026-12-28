package service

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gaze/internal/application/repository"
	"gaze/internal/types"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type rollbackTaskSpy struct {
	tasks []string
}

func (s *rollbackTaskSpy) Enqueue(task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	s.tasks = append(s.tasks, task.Type())
	return &asynq.TaskInfo{ID: "queued", Type: task.Type()}, nil
}

type rollbackPublisherSpy struct {
	calls []string
}

func (s *rollbackPublisherSpy) PublishKnowledgeChange(_ context.Context, tenantID uint64, knowledgeID string) {
	s.calls = append(s.calls, knowledgeID)
}

func TestDocumentVersionRollbackUsesFullReplacePipeline(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "rollback.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(
		&types.Knowledge{},
		&types.Chunk{},
		&types.ChunkRevision{},
		&types.DocVersion{},
		&types.DocVersionChunk{},
	))

	kb := &types.KnowledgeBase{
		ID:       "kb",
		TenantID: 7,
		Type:     types.KnowledgeBaseTypeDocument,
		QuestionGenerationConfig: &types.QuestionGenerationConfig{
			Enabled: true, QuestionCount: 3,
		},
	}
	kbLookup := &documentKBLookup{values: map[string]*types.KnowledgeBase{"kb": kb}}
	kvRepo := repository.NewKnowledgeRepository(db)
	chunkRepo := repository.NewChunkRepository(db)
	versionRepo := repository.NewDocumentVersionRepository(db)
	tasks := &rollbackTaskSpy{}
	publisher := &rollbackPublisherSpy{}
	svc := &documentVersionService{
		repo:          versionRepo,
		chunkRepo:     chunkRepo,
		knowledgeRepo: kvRepo,
		kbService:     kbLookup,
		task:          tasks,
		publisher:     publisher,
	}

	require.NoError(t, db.Create(&types.Knowledge{
		ID:              "doc",
		TenantID:        7,
		KnowledgeBaseID: "kb",
		Title:           "Doc",
		Type:            types.KnowledgeTypeManual,
		ParseStatus:     types.ParseStatusCompleted,
	}).Error)
	require.NoError(t, db.Create(&types.Chunk{
		ID:              "live-chunk",
		TenantID:        7,
		KnowledgeBaseID: "kb",
		KnowledgeID:     "doc",
		Content:         "# New\n\nNew body",
		ChunkType:       types.ChunkTypeText,
		ChunkIndex:      0,
		IsEnabled:       true,
	}).Error)
	require.NoError(t, db.Create(&types.ChunkRevision{
		ID:              "rev-1",
		TenantID:        7,
		KnowledgeBaseID: "kb",
		KnowledgeID:     "doc",
		ChunkID:         "live-chunk",
		Revision:        1,
		Content:         "old revision",
	}).Error)

	createSnapshot := func(seq int, chunks ...*types.DocVersionChunk) *types.DocVersion {
		version := &types.DocVersion{
			ID:              "ver-" + string(rune('0'+seq)),
			TenantID:        7,
			KnowledgeBaseID: "kb",
			KnowledgeID:     "doc",
			VersionSeq:      seq,
			VersionLabel:    versionLabel(seq),
			SourceType:      types.DocVersionSourceUpload,
			CreatedBy:       "owner",
			CreatedAt:       time.Now(),
		}
		for _, chunk := range chunks {
			chunk.TenantID = 7
			chunk.VersionID = version.ID
		}
		require.NoError(t, versionRepo.CreateDocVersion(context.Background(), version, chunks))
		return version
	}
	target := createSnapshot(0,
		&types.DocVersionChunk{ID: "snap-1", ChunkID: "old-1", ChunkIndex: 0, Content: "# Old\n\nOld body", IsEnabled: true},
		&types.DocVersionChunk{ID: "snap-2", ChunkID: "old-2", ChunkIndex: 1, Content: "Hidden content", IsEnabled: false},
	)
	createSnapshot(1,
		&types.DocVersionChunk{ID: "snap-3", ChunkID: "live-chunk", ChunkIndex: 0, Content: "# New\n\nNew body", IsEnabled: true},
	)

	ctx := types.WithCaller(context.Background(), types.Caller{TenantID: 7, UserID: "owner", Role: types.TenantRoleOwner})
	ctx = types.WithExecutionTenant(ctx, 7)

	version, err := svc.Rollback(ctx, 7, "kb", "doc", target.ID, "owner", "restore old")
	require.NoError(t, err)
	require.Equal(t, types.DocVersionSourceRollback, version.SourceType)
	require.Equal(t, target.ID, version.SourceID)
	require.Equal(t, "回滚至 V1.0", version.Title)
	require.Equal(t, 2, version.VersionSeq)

	chunks, err := chunkRepo.ListChunksByKnowledgeID(ctx, 7, "doc")
	require.NoError(t, err)
	require.NotEmpty(t, chunks)
	joined := ""
	for _, chunk := range chunks {
		require.NotEqual(t, "live-chunk", chunk.ID)
		require.True(t, chunk.IsEnabled)
		joined += chunk.Content
	}
	require.Contains(t, joined, "Old body")
	require.NotContains(t, joined, "Hidden content")
	require.NotContains(t, joined, "New body")

	var revisions int64
	require.NoError(t, db.Model(&types.ChunkRevision{}).
		Where("tenant_id = ? AND knowledge_id = ?", 7, "doc").
		Count(&revisions).Error)
	require.Zero(t, revisions)

	stored, err := kvRepo.GetKnowledgeByID(ctx, 7, "doc")
	require.NoError(t, err)
	require.Equal(t, types.EngineSyncStatusPending, stored.EngineSyncStatus)
	require.Equal(t, []string{"doc"}, publisher.calls)
	require.Contains(t, tasks.tasks, types.TypeQuestionGeneration)
}

func TestRollbackMarkdownExcludesDisabledSnapshotChunks(t *testing.T) {
	markdown := joinVersionChunksMarkdown([]*types.DocVersionChunk{
		{Content: "kept", IsEnabled: true},
		{Content: "hidden", IsEnabled: false},
		{Content: " ", IsEnabled: true},
		{Content: "also kept", IsEnabled: true},
	})
	require.Equal(t, "kept\n\nalso kept", strings.TrimSpace(markdown))
}
