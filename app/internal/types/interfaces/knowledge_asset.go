package interfaces

import (
	"context"
	"mime/multipart"

	"gaze/internal/types"
)

// KnowledgeAssetService owns KB image upload, content binding and reference
// scanning. The handler validates KB ownership before calling it.
type KnowledgeAssetService interface {
	Upload(ctx context.Context, kbID string, tenantID uint64, file *multipart.FileHeader) (*types.KnowledgeAssetUploadResult, error)
	// ImportBytes stores an image referenced by a Markdown import. It keeps the
	// legacy import limits (20MB, bmp/tiff) and records the import group.
	ImportBytes(ctx context.Context, kbID string, tenantID uint64, data []byte,
		originalName, assetGroup, originalPath string) (*types.KnowledgeAssetUploadResult, error)
	// CloneResourceForKB copies bytes into the destination KB asset store and
	// returns the new stable reference.
	CloneResourceForKB(ctx context.Context, srcRef, dstKBID string, tenantID uint64) (string, error)
	// ResolveAssetGroup returns desired, or desired-2/-3/... when the KB already
	// uses that group name, so a second import of the same folder stays
	// distinguishable in the asset metadata.
	ResolveAssetGroup(ctx context.Context, kbID string, tenantID uint64, desired string) (string, error)
	BindContent(ctx context.Context, kbID, knowledgeID, content string) (int, error)
}
