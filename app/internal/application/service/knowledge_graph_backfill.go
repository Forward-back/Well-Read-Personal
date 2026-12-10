package service

import (
	"context"
	"sync"

	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/robfig/cron/v3"
)

// KnowledgeGraphBackfillService builds missing document graph nodes/cards for
// KBs that already enabled graph indexing. Code sources are rebuilt by their
// normal sync path because their file roots are not persisted.
type KnowledgeGraphBackfillService struct {
	tenants   interfaces.TenantRepository
	kbs       interfaces.KnowledgeBaseService
	knowledge interfaces.KnowledgeRepository
	graph     interfaces.KnowledgeGraphRepository
	docGraph  interfaces.DocumentVersionService
	cron      *cron.Cron
	mu        sync.Mutex
	started   bool
}

// NewKnowledgeGraphBackfillService creates the daily backfill task.
func NewKnowledgeGraphBackfillService(
	tenants interfaces.TenantRepository,
	kbs interfaces.KnowledgeBaseService,
	knowledge interfaces.KnowledgeRepository,
	graph interfaces.KnowledgeGraphRepository,
	docGraph interfaces.DocumentVersionService,
) *KnowledgeGraphBackfillService {
	return &KnowledgeGraphBackfillService{
		tenants: tenants, kbs: kbs, knowledge: knowledge, graph: graph, docGraph: docGraph,
		cron: cron.New(cron.WithSeconds(), cron.WithChain(cron.Recover(cron.DefaultLogger))),
	}
}

// Start registers the daily 04:00 backfill.
func (s *KnowledgeGraphBackfillService) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return nil
	}
	if _, err := s.cron.AddFunc("0 0 4 * * *", func() {
		s.backfill(context.Background())
	}); err != nil {
		return err
	}
	s.cron.Start()
	s.started = true
	logger.Infof(ctx, "[GraphBackfill] started (daily 04:00)")
	return nil
}

// Stop halts the scheduler.
func (s *KnowledgeGraphBackfillService) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		return
	}
	<-s.cron.Stop().Done()
	s.started = false
}

func (s *KnowledgeGraphBackfillService) backfill(ctx context.Context) {
	if s.tenants == nil || s.kbs == nil || s.knowledge == nil || s.graph == nil || s.docGraph == nil {
		return
	}
	tenants, err := s.tenants.ListTenants(ctx)
	if err != nil {
		logger.Warnf(ctx, "[GraphBackfill] list tenants failed: %v", err)
		return
	}
	for _, tenant := range tenants {
		if tenant == nil {
			continue
		}
		kbs, err := s.kbs.ListKnowledgeBasesByTenantID(ctx, tenant.ID)
		if err != nil {
			logger.Warnf(ctx, "[GraphBackfill] tenant %d list KBs failed: %v", tenant.ID, err)
			continue
		}
		for _, kb := range kbs {
			if kb == nil || !kb.GraphEnabled {
				continue
			}
			docs, err := s.knowledge.ListKnowledgeByKnowledgeBaseID(ctx, tenant.ID, kb.ID)
			if err != nil {
				logger.Warnf(ctx, "[GraphBackfill] kb=%s list docs failed: %v", kb.ID, err)
				continue
			}
			rebuilt := 0
			for _, doc := range docs {
				if doc == nil || doc.Type == types.KnowledgeTypeCode || doc.Type == types.KnowledgeTypeFAQ {
					continue
				}
				nodes, err := s.graph.ListNodesByKnowledgeIDs(ctx, tenant.ID, []string{doc.ID})
				if err == nil && docGraphCardsReady(nodes) {
					continue
				}
				if err := s.docGraph.RebuildDocumentGraph(ctx, tenant.ID, kb.ID, doc.ID); err != nil {
					logger.Warnf(ctx, "[GraphBackfill] doc=%s failed: %v", doc.ID, err)
					continue
				}
				rebuilt++
			}
			if rebuilt > 0 {
				logger.Infof(ctx, "[GraphBackfill] kb=%s rebuilt=%d", kb.ID, rebuilt)
			}
		}
	}
}

// docGraphCardsReady reports whether every node already has a successfully
// synced card. A rebuild that failed to push a card leaves
// card_sync_status=failed; treating "nodes exist" as done would lose that card
// forever after a transient RAG outage.
func docGraphCardsReady(nodes []*types.KnowledgeNode) bool {
	if len(nodes) == 0 {
		return false
	}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.CardSyncStatus != types.CardSyncStatusSynced {
			return false
		}
	}
	return true
}
