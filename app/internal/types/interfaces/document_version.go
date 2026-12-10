package interfaces

import (
	"context"

	"gaze/internal/types"
)

// DocumentVersionRepository persists immutable document snapshots and applies
// rollback transactions.
type DocumentVersionRepository interface {
	CreateDocVersion(ctx context.Context, version *types.DocVersion, chunks []*types.DocVersionChunk) error
	// CreateDocVersionsBatch inserts several cloned snapshots in one
	// transaction so a clone never persists a partial history.
	CreateDocVersionsBatch(ctx context.Context, versions []*types.DocVersion, chunks map[string][]*types.DocVersionChunk) error
	GetLatestDocVersion(ctx context.Context, tenantID uint64, knowledgeID string) (*types.DocVersion, error)
	ListDocVersions(ctx context.Context, tenantID uint64, knowledgeID string) ([]*types.DocVersion, error)
	GetDocVersion(ctx context.Context, tenantID uint64, knowledgeID string, versionID string) (*types.DocVersion, []*types.DocVersionChunk, error)
	ListVersionChunkContents(ctx context.Context, tenantID uint64, knowledgeID string) ([]string, error)
	ApplyDocVersionRollback(ctx context.Context, payload *types.DocVersionRollbackTx) error
	ApplyDocContentReplace(ctx context.Context, payload *types.DocContentReplaceTx) error
}

// DocumentVersionService snapshots documents and performs immutable rollback.
type DocumentVersionService interface {
	EnsureInitialVersion(ctx context.Context, tenantID uint64, kbID, knowledgeID, actorID string) (*types.DocVersion, error)
	CreateVersion(ctx context.Context, tenantID uint64, kbID, knowledgeID, sourceType, sourceID, title, description, actorID string) (*types.DocVersion, error)
	ListVersions(ctx context.Context, tenantID uint64, kbID, knowledgeID string) ([]*types.DocVersion, error)
	LatestVersion(ctx context.Context, tenantID uint64, knowledgeID string) (*types.DocVersion, error)
	GetVersion(ctx context.Context, tenantID uint64, kbID, knowledgeID, versionID string) (*types.DocVersion, []*types.DocVersionChunk, error)
	CompareVersions(ctx context.Context, tenantID uint64, kbID, knowledgeID, fromVersionID, toVersionID string) (*types.DocVersionCompareResponse, error)
	Rollback(ctx context.Context, tenantID uint64, kbID, knowledgeID, versionID, actorID, comment string) (*types.DocVersion, error)
	RecordManualEdit(ctx context.Context, tenantID uint64, kbID, knowledgeID, actorID string) error
	// CreateVersionWithAudit snapshots the current text chunks and records the
	// agent session/message/tool that produced the change.
	CreateVersionWithAudit(
		ctx context.Context, tenantID uint64, kbID, knowledgeID,
		sourceType, sourceID, title, description, actorID string,
		audit types.DocVersionAudit,
	) (*types.DocVersion, error)
	// CommitAgentContent replaces a document's chunk set and snapshots it in one
	// transaction, marking engine sync pending.
	CommitAgentContent(ctx context.Context, req *types.AgentContentCommit) (*types.DocVersion, error)
	// RebuildDocumentGraph refreshes doc/section nodes and cards after a
	// document copy or non-versioned content change.
	RebuildDocumentGraph(ctx context.Context, tenantID uint64, kbID, knowledgeID string) error
	// CloneVersions copies retained snapshots into a newly cloned document and
	// rewrites image references to the destination KB.
	CloneVersions(ctx context.Context, srcTenantID uint64, srcKB, srcKnowledge string,
		dstTenantID uint64, dstKB, dstKnowledge string) error
}
