package service

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/robfig/cron/v3"
)

const knowledgeAssetOrphanGrace = 24 * time.Hour

// KnowledgeAssetReconcileService recomputes the live image references of every
// document (current chunks, retained versions, drafts/conflicts and pending
// dry-runs), repairs attachment bindings, then reclaims only zero-binding KB
// images older than the grace period.
type KnowledgeAssetReconcileService struct {
	repo      interfaces.ResourceRepository
	catalog   interfaces.ResourceCatalog
	fileSvc   interfaces.FileService
	tenants   interfaces.TenantRepository
	kbService interfaces.KnowledgeBaseService
	knowledge interfaces.KnowledgeRepository
	chunks    interfaces.ChunkRepository
	versions  interfaces.DocumentVersionRepository
	drafts    interfaces.DocumentDraftRepository
	pending   interfaces.AgentPendingRepository
	cron      *cron.Cron
	mu        sync.Mutex
	started   bool
}

// NewKnowledgeAssetReconcileService creates the daily asset reconciliation task.
func NewKnowledgeAssetReconcileService(
	repo interfaces.ResourceRepository,
	catalog interfaces.ResourceCatalog,
	fileSvc interfaces.FileService,
	tenants interfaces.TenantRepository,
	kbService interfaces.KnowledgeBaseService,
	knowledge interfaces.KnowledgeRepository,
	chunks interfaces.ChunkRepository,
	versions interfaces.DocumentVersionRepository,
	drafts interfaces.DocumentDraftRepository,
	pending interfaces.AgentPendingRepository,
) *KnowledgeAssetReconcileService {
	return &KnowledgeAssetReconcileService{
		repo: repo, catalog: catalog, fileSvc: fileSvc, tenants: tenants,
		kbService: kbService, knowledge: knowledge, chunks: chunks,
		versions: versions, drafts: drafts, pending: pending,
		cron: cron.New(cron.WithSeconds(), cron.WithChain(cron.Recover(cron.DefaultLogger))),
	}
}

// Start registers a daily 03:30 sweep.
func (s *KnowledgeAssetReconcileService) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return nil
	}
	if !knowledgeAssetReconcileEnabled() {
		logger.Infof(ctx, "[AssetReconcile] disabled")
		return nil
	}
	if _, err := s.cron.AddFunc("0 30 3 * * *", func() {
		s.reconcile(context.Background())
	}); err != nil {
		return err
	}
	s.cron.Start()
	s.started = true
	logger.Infof(ctx, "[AssetReconcile] started (daily 03:30)")
	return nil
}

// Stop halts the cron scheduler.
func (s *KnowledgeAssetReconcileService) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		return
	}
	<-s.cron.Stop().Done()
	s.started = false
}

func (s *KnowledgeAssetReconcileService) reconcile(ctx context.Context) {
	if s.repo == nil || s.catalog == nil || s.fileSvc == nil || s.tenants == nil ||
		s.kbService == nil || s.knowledge == nil || s.chunks == nil {
		return
	}
	if !knowledgeAssetReconcileEnabled() {
		return
	}
	tenants, err := s.tenants.ListTenants(ctx)
	if err != nil {
		logger.Warnf(ctx, "[AssetReconcile] list tenants failed: %v", err)
		return
	}
	stats := reconcileStats{}
	for _, tenant := range tenants {
		if tenant == nil {
			continue
		}
		drafts, draftsErr := s.allDrafts(ctx, tenant.ID)
		pending, pendingErr := s.allPending(ctx, tenant.ID)
		if draftsErr != nil || pendingErr != nil {
			logger.Warnf(ctx, "[AssetReconcile] tenant %d reference sources failed: drafts=%v pending=%v",
				tenant.ID, draftsErr, pendingErr)
			continue
		}
		kbs, err := s.kbService.ListKnowledgeBasesByTenantID(ctx, tenant.ID)
		if err != nil {
			logger.Warnf(ctx, "[AssetReconcile] tenant %d list KBs failed: %v", tenant.ID, err)
			continue
		}
		for _, kb := range kbs {
			if kb == nil {
				continue
			}
			docs, err := s.knowledge.ListKnowledgeByKnowledgeBaseID(ctx, tenant.ID, kb.ID)
			if err != nil {
				logger.Warnf(ctx, "[AssetReconcile] list docs kb=%s failed: %v", kb.ID, err)
				continue
			}
			for _, doc := range docs {
				if doc == nil {
					continue
				}
				s.reconcileDocument(ctx, tenant.ID, kb.ID, doc, drafts, pending, &stats)
			}
		}
		if released, err := s.repo.ReleaseMissingKnowledgeBindings(ctx, tenant.ID); err != nil {
			logger.Warnf(ctx, "[AssetReconcile] release missing owners failed: %v", err)
			stats.failed++
		} else {
			stats.released += int(released)
		}
		s.reclaimOrphans(ctx, tenant.ID, &stats)
	}
	logger.Infof(ctx,
		"[AssetReconcile] bind=%d release=%d reclaimed=%d failed=%d",
		stats.bound, stats.released, stats.reclaimed, stats.failed)
}

func (s *KnowledgeAssetReconcileService) allDrafts(
	ctx context.Context, tenantID uint64,
) (map[string][]*types.DocDraft, error) {
	if s.drafts == nil {
		return nil, nil
	}
	rows, err := s.drafts.ListByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]*types.DocDraft)
	for _, row := range rows {
		if row != nil {
			out[row.KnowledgeID] = append(out[row.KnowledgeID], row)
		}
	}
	return out, nil
}

func (s *KnowledgeAssetReconcileService) allPending(
	ctx context.Context, tenantID uint64,
) (map[string][]*types.AgentPendingTask, error) {
	if s.pending == nil {
		return nil, nil
	}
	rows, err := s.pending.ListOpenByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]*types.AgentPendingTask)
	for _, task := range rows {
		if task == nil {
			continue
		}
		var targets []string
		_ = json.Unmarshal(task.TargetKnowledgeIDs, &targets)
		for _, id := range targets {
			if strings.TrimSpace(id) != "" {
				out[id] = append(out[id], task)
			}
		}
	}
	return out, nil
}

func (s *KnowledgeAssetReconcileService) reconcileDocument(
	ctx context.Context, tenantID uint64, kbID string, doc *types.Knowledge,
	drafts map[string][]*types.DocDraft,
	pending map[string][]*types.AgentPendingTask,
	stats *reconcileStats,
) {
	knowledgeID := doc.ID
	expected := make(map[string]struct{})
	addContent := func(text string) {
		for _, ref := range types.ScanResourceReferences(text) {
			expected[ref] = struct{}{}
		}
	}
	// Manual documents keep their body in metadata, not in chunks. Drafts are
	// never chunked and a pending/failed publish has no chunks yet, so this is
	// the only reference source for them.
	if doc.IsManual() {
		if meta, err := doc.ManualMetadata(); err == nil && meta != nil {
			addContent(meta.Content)
		}
	}
	if s.chunks != nil {
		chunks, listErr := s.chunks.ListAllChunksByKnowledgeID(ctx, tenantID, knowledgeID)
		if listErr != nil {
			stats.failed++
			logger.Warnf(ctx, "[AssetReconcile] list chunks %s failed: %v", knowledgeID, listErr)
			return
		}
		for _, chunk := range chunks {
			if chunk != nil {
				addContent(chunk.Content)
				addContent(chunk.SourceContent)
				addContent(chunk.ImageInfo)
			}
		}
	}
	if s.versions != nil {
		contents, err := s.versions.ListVersionChunkContents(ctx, tenantID, knowledgeID)
		if err != nil {
			stats.failed++
			logger.Warnf(ctx, "[AssetReconcile] list versions %s failed: %v", knowledgeID, err)
			return
		}
		for _, content := range contents {
			addContent(content)
		}
	}
	for _, draft := range drafts[knowledgeID] {
		if draft != nil {
			addContent(draft.Content)
			addContent(draft.ConflictContent)
		}
	}
	for _, task := range pending[knowledgeID] {
		if task != nil {
			addContent(string(task.DryRun))
		}
	}

	desiredIDs := make(map[string]struct{})
	for ref := range expected {
		resource, err := s.catalog.Resolve(ctx, ref)
		if err != nil {
			// "not found" is also an error, but a transient DB failure must not
			// be treated as "reference removed": that would release the
			// binding and let reclaimOrphans delete a still-referenced image.
			// Keep this document's bindings and retry on the next sweep.
			stats.failed++
			logger.Warnf(ctx, "[AssetReconcile] resolve %s for %s failed: %v", ref, knowledgeID, err)
			return
		}
		if resource == nil || resource.Kind != "image" {
			continue
		}
		if resource.KBID != "" && resource.KBID != kbID {
			continue
		}
		desiredIDs[resource.ID] = struct{}{}
		if err := s.repo.CreateBinding(ctx, &types.ResourceBinding{
			ResourceID: resource.ID,
			TenantID:   tenantID,
			OwnerType:  types.ResourceOwnerKnowledge,
			OwnerID:    knowledgeID,
			Relation:   types.ResourceRelationAttachment,
		}); err != nil {
			stats.failed++
			continue
		}
		stats.bound++
	}

	bindings, err := s.repo.ListBindingsByOwner(ctx, tenantID,
		types.ResourceOwnerKnowledge, knowledgeID, types.ResourceRelationAttachment)
	if err != nil {
		stats.failed++
		return
	}
	for _, binding := range bindings {
		if binding == nil {
			continue
		}
		if _, ok := desiredIDs[binding.ResourceID]; ok {
			continue
		}
		resource, err := s.repo.GetByID(ctx, binding.ResourceID)
		if err != nil || resource == nil {
			continue
		}
		if resource.KBID == "" || resource.KBID != kbID {
			continue
		}
		if err := s.repo.ReleaseBinding(ctx, binding.ResourceID,
			types.ResourceOwnerKnowledge, knowledgeID, types.ResourceRelationAttachment); err != nil {
			stats.failed++
			continue
		}
		stats.released++
	}
}

func (s *KnowledgeAssetReconcileService) reclaimOrphans(
	ctx context.Context, tenantID uint64, stats *reconcileStats,
) {
	olderThan := time.Now().Add(-knowledgeAssetOrphanGrace)
	orphans, err := s.repo.ListOrphanImages(ctx, tenantID, olderThan)
	if err != nil {
		logger.Warnf(ctx, "[AssetReconcile] tenant %d list orphans failed: %v", tenantID, err)
		return
	}
	for _, resource := range orphans {
		if resource == nil {
			continue
		}
		ref := types.BuildResourcePath(resource.Handle)
		if err := s.fileSvc.DeleteFile(ctx, ref); err != nil {
			stats.failed++
			logger.Warnf(ctx, "[AssetReconcile] reclaim %s failed: %v", ref, err)
			continue
		}
		stats.reclaimed++
	}
}

type reconcileStats struct {
	bound     int
	released  int
	reclaimed int
	failed    int
}

func knowledgeAssetReconcileEnabled() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("KNOWLEDGE_ASSET_RECONCILE_ENABLED")))
	return v != "0" && v != "false" && v != "off" && v != "no"
}
