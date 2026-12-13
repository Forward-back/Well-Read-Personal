package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	werrors "gaze/internal/errors"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	secutils "gaze/internal/utils"
	"github.com/google/uuid"
)

const maxKnowledgeImagesPerDocument = 60

func validateContentImageCount(content string) error {
	if len(types.ScanResourceReferences(content)) > maxKnowledgeImagesPerDocument {
		return werrors.NewValidationError("单文档引用图片不能超过 60 张")
	}
	return nil
}

const (
	knowledgeAssetMaxBytes       = 10 << 20
	knowledgeAssetImportMaxBytes = 20 << 20
	knowledgeAssetMaxPixels      = 50_000_000
)

var knowledgeAssetMIME = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

var knowledgeAssetImportMIME = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"image/bmp":  ".bmp",
	"image/tiff": ".tif",
}

type knowledgeAssetService struct {
	repo    interfaces.ResourceRepository
	catalog interfaces.ResourceCatalog
	fileSvc interfaces.FileService
}

// NewKnowledgeAssetService creates the KB image asset service.
func NewKnowledgeAssetService(
	repo interfaces.ResourceRepository,
	catalog interfaces.ResourceCatalog,
	fileSvc interfaces.FileService,
) interfaces.KnowledgeAssetService {
	return &knowledgeAssetService{repo: repo, catalog: catalog, fileSvc: fileSvc}
}

func (s *knowledgeAssetService) Upload(
	ctx context.Context, kbID string, tenantID uint64, file *multipart.FileHeader,
) (*types.KnowledgeAssetUploadResult, error) {
	if file == nil {
		return nil, fmt.Errorf("asset upload requires a file")
	}
	if file.Size > knowledgeAssetMaxBytes {
		return nil, fmt.Errorf("image exceeds 10MB")
	}
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("open upload: %w", err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, knowledgeAssetMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read upload: %w", err)
	}
	originalName := filepath.Base(strings.TrimSpace(file.Filename))
	return s.storeAsset(ctx, kbID, tenantID, data, originalName, file.Filename,
		"", knowledgeAssetMaxBytes, knowledgeAssetMIME)
}

func (s *knowledgeAssetService) CloneResourceForKB(
	ctx context.Context, srcRef, dstKBID string, tenantID uint64,
) (string, error) {
	source, err := s.catalog.Resolve(ctx, srcRef)
	if err != nil {
		return "", err
	}
	if source == nil || source.Kind != "image" {
		return "", fmt.Errorf("source is not an image asset")
	}
	if source.KBID == dstKBID {
		return srcRef, nil
	}
	// A KB-less image owned by the same tenant is a clone intermediate
	// (legacy image bytes copied by CloneChunk). Adopt it instead of copying
	// again: a second copy would leave the intermediate unreferenced and
	// invisible to orphan reclaim (kb_id empty).
	if source.KBID == "" && source.TenantID == tenantID {
		if err := s.repo.UpdateKBID(ctx, source.ID, dstKBID); err != nil {
			return "", fmt.Errorf("adopt cloned asset: %w", err)
		}
		return srcRef, nil
	}
	reader, err := s.fileSvc.GetFile(ctx, srcRef)
	if err != nil {
		return "", fmt.Errorf("read source asset: %w", err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, knowledgeAssetImportMaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("buffer source asset: %w", err)
	}
	result, err := s.storeAsset(ctx, dstKBID, tenantID, data,
		source.OriginalName, "", source.AssetGroup, knowledgeAssetImportMaxBytes, knowledgeAssetImportMIME)
	if err != nil {
		return "", err
	}
	return result.Reference, nil
}

func (s *knowledgeAssetService) ImportBytes(
	ctx context.Context, kbID string, tenantID uint64, data []byte,
	originalName, assetGroup, originalPath string,
) (*types.KnowledgeAssetUploadResult, error) {
	return s.storeAsset(ctx, kbID, tenantID, data, originalName, originalPath,
		assetGroup, knowledgeAssetImportMaxBytes, knowledgeAssetImportMIME)
}

func (s *knowledgeAssetService) storeAsset(
	ctx context.Context, kbID string, tenantID uint64, data []byte,
	originalName, originalPath, assetGroup string, maxBytes int64,
	allowed map[string]string,
) (*types.KnowledgeAssetUploadResult, error) {
	if tenantID == 0 || strings.TrimSpace(kbID) == "" {
		return nil, fmt.Errorf("asset upload requires kb and tenant")
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty image")
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("image exceeds %dMB", maxBytes>>20)
	}
	mimeType := http.DetectContentType(data)
	if mimeType == "application/octet-stream" {
		ext := strings.ToLower(filepath.Ext(originalName))
		if ext == ".tif" || ext == ".tiff" {
			mimeType = "image/tiff"
		} else if ext == ".bmp" {
			mimeType = "image/bmp"
		}
	}
	ext, ok := allowed[mimeType]
	if !ok {
		return nil, fmt.Errorf("unsupported image type: %s", mimeType)
	}
	if cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(data)); cfgErr == nil {
		if int64(cfg.Width)*int64(cfg.Height) > knowledgeAssetMaxPixels {
			return nil, fmt.Errorf("image exceeds 50 megapixels")
		}
	}

	sum := sha256.Sum256(data)
	contentHash := hex.EncodeToString(sum[:])
	existing, err := s.repo.FindActiveImage(ctx, tenantID, kbID, contentHash)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &types.KnowledgeAssetUploadResult{
			Reference:    types.BuildResourcePath(existing.Handle),
			Handle:       existing.Handle,
			MimeType:     existing.MimeType,
			Size:         existing.Size,
			OriginalName: existing.OriginalName,
			Deduped:      true,
			AssetGroup:   existing.AssetGroup,
		}, nil
	}

	originalName = filepath.Base(strings.TrimSpace(originalName))
	if safe, safeErr := secutils.SafeFileName(originalName); safeErr == nil {
		originalName = safe
	}
	if originalName == "" {
		originalName = "image" + ext
	}
	metaRaw, _ := json.Marshal(map[string]string{"original_path": originalPath})
	relativePath := fmt.Sprintf("%d/knowledge-assets/%s/%s%s", tenantID, kbID, contentHash, ext)
	registration := interfaces.ResourceRegistration{
		Kind:         "image",
		MimeType:     mimeType,
		OriginalName: originalName,
		Size:         int64(len(data)),
		ContentHash:  contentHash,
		KBID:         kbID,
		AssetGroup:   assetGroup,
		Metadata:     types.JSON(metaRaw),
	}
	writer, ok := s.fileSvc.(interfaces.DeterministicFileWriter)
	if !ok {
		return nil, fmt.Errorf("storage backend does not support deterministic asset writes")
	}
	ref, err := writer.SaveBytesAt(ctx, data, tenantID, relativePath, registration)
	if err != nil {
		return nil, err
	}
	resource, err := s.catalog.Resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	return &types.KnowledgeAssetUploadResult{
		Reference:    ref,
		Handle:       resource.Handle,
		MimeType:     mimeType,
		Size:         int64(len(data)),
		OriginalName: originalName,
		Deduped:      false,
		AssetGroup:   resource.AssetGroup,
	}, nil
}

func (s *knowledgeAssetService) ResolveAssetGroup(
	ctx context.Context, kbID string, tenantID uint64, desired string,
) (string, error) {
	desired = sanitizeAssetGroup(desired)
	if desired == "" {
		desired = "文件夹导入"
	}
	groups, err := s.repo.ListAssetGroups(ctx, tenantID, kbID)
	if err != nil {
		return "", err
	}
	taken := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		taken[group] = struct{}{}
	}
	if _, exists := taken[desired]; !exists {
		return desired, nil
	}
	for i := 2; i <= 999; i++ {
		candidate := truncateUTF8(desired, 120) + "-" + strconv.Itoa(i)
		if _, exists := taken[candidate]; !exists {
			return candidate, nil
		}
	}
	return truncateUTF8(desired, 110) + "-" + uuid.NewString()[:8], nil
}

// sanitizeAssetGroup strips control characters and path separators so a folder
// name cannot leak into logs or storage metadata as a path-like string.
func sanitizeAssetGroup(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 0x20 || r == 0x7f {
			return '-'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	name = strings.Trim(name, ".")
	return truncateUTF8(name, 128)
}

func (s *knowledgeAssetService) BindContent(
	ctx context.Context, kbID, knowledgeID, content string,
) (int, error) {
	if strings.TrimSpace(kbID) == "" || strings.TrimSpace(knowledgeID) == "" {
		return 0, fmt.Errorf("binding requires kb and knowledge id")
	}
	callerTenant, _ := types.TenantIDFromContext(ctx)
	bound := 0
	for _, ref := range types.ScanResourceReferences(content) {
		resource, err := s.catalog.Resolve(ctx, ref)
		if err != nil || resource == nil {
			continue
		}
		if callerTenant != 0 && resource.TenantID != callerTenant {
			continue
		}
		if resource.KBID != "" && resource.KBID != kbID {
			continue
		}
		if resource.Kind != "image" {
			continue
		}
		if err := s.repo.CreateBinding(ctx, &types.ResourceBinding{
			ResourceID: resource.ID,
			TenantID:   resource.TenantID,
			OwnerType:  types.ResourceOwnerKnowledge,
			OwnerID:    knowledgeID,
			Relation:   types.ResourceRelationAttachment,
		}); err != nil {
			return bound, err
		}
		bound++
	}
	return bound, nil
}
