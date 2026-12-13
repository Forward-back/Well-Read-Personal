package interfaces

import (
	"context"
	"time"

	"gaze/internal/types"
)

// ResourceCleaner owns process-lifetime cleanup callbacks (database clients,
// worker pools, etc.). It is unrelated to persisted StoredResource records.
type ResourceCleaner interface {
	Register(cleanup types.CleanupFunc)
	RegisterWithName(name string, cleanup types.CleanupFunc)
	Cleanup(ctx context.Context) []error
}

// ResourceRepository persists stable resource identities, ownership bindings,
// and ownership bindings.
type ResourceRepository interface {
	Create(ctx context.Context, resource *types.StoredResource) error
	GetByID(ctx context.Context, id string) (*types.StoredResource, error)
	GetByHandle(ctx context.Context, handle string) (*types.StoredResource, error)
	GetByTenantLocation(ctx context.Context, tenantID uint64, locationHash string) (*types.StoredResource, error)
	MarkDeleted(ctx context.Context, id string) error
	// UpdateKBID assigns a KB-less image (e.g. a clone intermediate) to a KB so
	// orphan reclaim can track it.
	UpdateKBID(ctx context.Context, id, kbID string) error
	CreateBinding(ctx context.Context, binding *types.ResourceBinding) error
	DeleteBinding(ctx context.Context, resourceID, ownerType, ownerID string) error
	ReleaseBinding(ctx context.Context, resourceID, ownerType, ownerID, relation string) error
	ListBindingsByOwner(ctx context.Context, tenantID uint64, ownerType, ownerID, relation string) ([]*types.ResourceBinding, error)
	FindActiveImage(ctx context.Context, tenantID uint64, kbID, contentHash string) (*types.StoredResource, error)
	// ListActiveByKB returns active knowledge assets owned by one KB.
	ListActiveByKB(ctx context.Context, tenantID uint64, kbID string) ([]*types.StoredResource, error)
	// ListAssetGroups returns the distinct non-empty image groups of one KB.
	// Import flows use it to suffix a new group when the name is already taken.
	ListAssetGroups(ctx context.Context, tenantID uint64, kbID string) ([]string, error)
	// DeleteBindingsByKB removes every binding whose resource belongs to the KB.
	DeleteBindingsByKB(ctx context.Context, tenantID uint64, kbID string) error
	ListOrphanImages(ctx context.Context, tenantID uint64, olderThan time.Time) ([]*types.StoredResource, error)
	ReleaseMissingKnowledgeBindings(ctx context.Context, tenantID uint64) (int64, error)
	CountBindings(ctx context.Context, resourceID string) (int64, error)
	IsReferencedByKnowledgeBase(
		ctx context.Context,
		tenantID uint64,
		kbID, resourceID string,
	) (bool, error)
	GetMessageFileBindings(
		ctx context.Context,
		tenantID uint64,
		resourceID, messageID string,
	) (*types.MessageFileBindings, error)
}

// ResourceRegistration describes one physical object at registration time.
type ResourceRegistration struct {
	Kind         string
	MimeType     string
	OriginalName string
	Size         int64
	ContentHash  string
	Temporary    bool
	KBID         string
	AssetGroup   string
	Metadata     types.JSON
}

// ResourceCatalog maps public resource references to internal storage
// locations and manages their access capabilities.
type ResourceCatalog interface {
	Register(ctx context.Context, tenantID uint64, physicalPath string, meta ResourceRegistration) (string, error)
	Resolve(ctx context.Context, reference string) (*types.StoredResource, error)
	ResolvePath(ctx context.Context, value string) (string, *types.StoredResource, error)
	Bind(ctx context.Context, reference, ownerType, ownerID, relation string) error
	// Release drops one owner's claim on a resource and reports how many
	// claims remain. Callers use the count to decide whether the bytes may be
	// deleted: a resource still referenced by another owner — the assistant
	// message an answer was saved from, a second knowledge entry — must
	// survive the owner being removed.
	//
	// remaining is -1 when the answer is unknown (the reference is not a
	// catalog handle, or the count could not be read), which callers should
	// treat as "delete as before" rather than as "keep forever".
	Release(ctx context.Context, reference, ownerType, ownerID string) (remaining int64, err error)
	MarkDeleted(ctx context.Context, reference string) error
	CreateAccessGrant(ctx context.Context, reference string, ttl time.Duration) (string, error)
	ResolveAccessGrant(ctx context.Context, token string) (*types.StoredResource, error)
}

// KBResourceLookup verifies an explicit binding to a live knowledge document.
// Text references and common storage tenancy never establish ownership.
type KBResourceLookup interface {
	IsReferencedByKnowledgeBase(ctx context.Context, tenantID uint64, kbID, reference string) (bool, error)
}

// MessageFileBindingLookup resolves explicit KB and message-artifact bindings.
// Only the catalog can turn a raw locator into a registered resource identity.
type MessageFileBindingLookup interface {
	GetMessageFileBindings(
		ctx context.Context,
		tenantID uint64,
		reference, messageID string,
	) (*types.MessageFileBindings, error)
}
