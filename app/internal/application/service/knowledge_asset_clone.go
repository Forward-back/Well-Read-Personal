package service

import (
	"context"
	"strings"

	"gaze/internal/logger"
	"gaze/internal/types"
)

// cloneDocumentAssets rewrites resource:// references in a freshly cloned
// document to objects owned by the destination KB, binds them to the clone,
// and rebuilds the document graph. Non-image or stale references are kept
// unchanged so one bad handle cannot block a whole KB clone.
func (s *knowledgeService) cloneDocumentAssets(
	ctx context.Context, src, dst *types.Knowledge,
) error {
	if s.assetService == nil || src == nil || dst == nil {
		return nil
	}
	chunks, err := s.chunkRepo.ListAllChunksByKnowledgeID(ctx, dst.TenantID, dst.ID)
	if err != nil {
		return err
	}
	cache := make(map[string]string)
	rewrite := func(text string) string {
		if text == "" {
			return text
		}
		for _, ref := range types.ScanResourceReferences(text) {
			next, ok := cache[ref]
			if !ok {
				cloned, cloneErr := s.assetService.CloneResourceForKB(
					ctx, ref, dst.KnowledgeBaseID, dst.TenantID)
				if cloneErr != nil {
					logger.Warnf(ctx, "[clone] skip asset %s for %s: %v", ref, dst.ID, cloneErr)
					cache[ref] = ref
					continue
				}
				cache[ref] = cloned
				next = cloned
			}
			text = strings.ReplaceAll(text, ref, next)
		}
		return text
	}
	combined := strings.Builder{}
	pending := make([]*types.Chunk, 0)
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		content := rewrite(chunk.Content)
		imageInfo := rewrite(chunk.ImageInfo)
		sourceContent := rewrite(chunk.SourceContent)
		if content != chunk.Content || imageInfo != chunk.ImageInfo || sourceContent != chunk.SourceContent {
			chunk.Content = content
			chunk.ImageInfo = imageInfo
			chunk.SourceContent = sourceContent
			pending = append(pending, chunk)
		}
		combined.WriteString(content)
		combined.WriteString("\n")
		combined.WriteString(imageInfo)
		combined.WriteString("\n")
		combined.WriteString(sourceContent)
		combined.WriteString("\n")
	}
	if len(cache) > 0 {
		if _, err := s.assetService.BindContent(ctx, dst.KnowledgeBaseID, dst.ID, combined.String()); err != nil {
			return err
		}
	}
	for _, chunk := range pending {
		if err := s.chunkRepo.UpdateChunk(ctx, chunk); err != nil {
			return err
		}
	}
	if s.docVersions != nil {
		if err := s.docVersions.RebuildDocumentGraph(ctx, dst.TenantID, dst.KnowledgeBaseID, dst.ID); err != nil {
			logger.Warnf(ctx, "[clone] rebuild graph %s failed: %v", dst.ID, err)
		}
	}
	return nil
}
