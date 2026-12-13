package service

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"

	werrors "gaze/internal/errors"
	"gaze/internal/infrastructure/docparser"
	"gaze/internal/logger"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/google/uuid"
)

const (
	maxMarkdownArchiveEntries     = 10_000
	maxMarkdownArchiveEntryBytes  = 32 << 20
	maxMarkdownArchiveTotalBytes  = 512 << 20
	maxMarkdownArchiveMarkdownMax = 16 << 20
	maxMarkdownArchiveImages      = 1_000
	maxMarkdownArchiveImageBytes  = 20 << 20
	maxMarkdownArchiveReasons     = 10
	// maxMarkdownArchiveImagesPerDocument caps distinct images per Markdown
	// entry so one figure-heavy note cannot flood the multimodal queue.
	maxMarkdownArchiveImagesPerDocument = 60
)

var markdownArchiveImageExtensions = map[string]struct{}{
	"png": {}, "jpg": {}, "jpeg": {}, "gif": {}, "webp": {}, "bmp": {}, "tif": {}, "tiff": {},
}

type markdownImportEntry struct {
	name string
	size int64
	open func() (io.ReadCloser, error)
}

func (e markdownImportEntry) read(max int64) ([]byte, error) {
	if e.open == nil {
		return nil, fmt.Errorf("markdown import entry %q has no reader", e.name)
	}
	rc, err := e.open()
	if err != nil {
		return nil, fmt.Errorf("open entry %q: %w", e.name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, max+1))
	if err != nil {
		return nil, fmt.Errorf("read entry %q: %w", e.name, err)
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("entry %q exceeds %d bytes", e.name, max)
	}
	return data, nil
}

// CreateKnowledgeFromMarkdownArchive imports a zip of Markdown files. Every
// Markdown entry becomes its own knowledge record; images referenced by
// relative paths are saved to the KB's storage backend and rewritten in the
// stored Markdown so the normal multimodal pipeline can OCR/caption them.
// Remote and absolute image references are skipped and reported.
func (s *knowledgeService) CreateKnowledgeFromMarkdownArchive(
	ctx context.Context,
	kbID string,
	file *multipart.FileHeader,
	metadata map[string]string,
	enableMultimodel *bool,
	tagIDs []string,
	channel string,
	processOverrides *types.KnowledgeProcessOverrides,
) (*types.MarkdownArchiveImportResult, error) {
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		return nil, err
	}
	if kb == nil {
		return nil, werrors.NewNotFoundError("知识库不存在")
	}
	if kb.Type == types.KnowledgeBaseTypeFAQ {
		return nil, werrors.NewBadRequestError("FAQ 知识库不支持文件上传，请使用 FAQ 导入功能")
	}

	archive, err := readUploadedFile(file, maxMarkdownArchiveTotalBytes)
	if err != nil {
		return nil, err
	}
	entries, err := indexMarkdownArchive(archive)
	if err != nil {
		return nil, err
	}

	markdownEntries := make([]markdownImportEntry, 0)
	for _, entry := range entries {
		if isMarkdownArchiveName(entry.name) {
			markdownEntries = append(markdownEntries, entry)
		}
	}
	if len(markdownEntries) == 0 {
		return nil, werrors.NewBadRequestError("压缩包中未找到 Markdown 文件")
	}

	tenantID, _ := ctx.Value(types.TenantIDContextKey).(uint64)
	fileSvc := s.resolveFileService(ctx, kb)
	archiveLookup := newMarkdownArchiveLookup(entries)

	multimodal := enableMultimodel
	if multimodal == nil {
		enabled := true
		multimodal = &enabled
	}
	imageCache := make(map[string]string)
	imageHashes := make(map[string]string)
	groupCache := make(map[string]string)
	assetGroup := s.resolveImportGroup(ctx, kb.ID, tenantID,
		markdownArchiveGroup(entries, file.Filename), groupCache)

	result := &types.MarkdownArchiveImportResult{
		MarkdownCount: len(markdownEntries),
		Documents:     make([]types.MarkdownArchiveDocument, 0, len(markdownEntries)),
	}
	for _, entry := range markdownEntries {
		doc, importErr := s.importMarkdownEntry(
			ctx, kb, entry, archiveLookup, imageCache, imageHashes, fileSvc, tenantID,
			metadata, multimodal, tagIDs, channel, processOverrides, assetGroup, "",
		)
		if importErr != nil {
			message := importErr.Error()
			if dup, ok := importErr.(*types.DuplicateKnowledgeError); ok && dup.Knowledge != nil {
				message = fmt.Sprintf("文档已存在：%s", dup.Knowledge.FileName)
			}
			logger.Warnf(ctx, "[MarkdownArchive] import %s failed: %v", entry.name, importErr)
			result.Errors = append(result.Errors, types.MarkdownArchiveError{
				Entry:   entry.name,
				Message: message,
			})
			continue
		}
		result.Documents = append(result.Documents, *doc)
		result.ImagesImported += doc.ImagesImported
		result.ImagesSkipped += doc.ImagesSkipped
	}
	return result, nil
}

// CreateKnowledgeFromMarkdownFolder imports a folder-picker upload through the
// same Markdown rewrite pipeline as the zip import. Only images referenced by
// the uploaded Markdown files are stored; unreferenced images stay client-side.
func (s *knowledgeService) CreateKnowledgeFromMarkdownFolder(
	ctx context.Context,
	kbID string,
	files []*types.MarkdownFolderImportFile,
	metadata map[string]string,
	enableMultimodel *bool,
	tagIDs []string,
	channel string,
	processOverrides *types.KnowledgeProcessOverrides,
	targetFolder string,
) (*types.MarkdownArchiveImportResult, error) {
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		return nil, err
	}
	if kb == nil {
		return nil, werrors.NewNotFoundError("知识库不存在")
	}
	if kb.Type == types.KnowledgeBaseTypeFAQ {
		return nil, werrors.NewBadRequestError("FAQ 知识库不支持文件上传，请使用 FAQ 导入功能")
	}
	if len(files) == 0 {
		return nil, werrors.NewBadRequestError("缺少上传文件")
	}
	if len(files) > maxMarkdownArchiveEntries {
		return nil, werrors.NewBadRequestError(
			fmt.Sprintf("文件夹条目超过上限（%d）", maxMarkdownArchiveEntries))
	}

	entries := make([]markdownImportEntry, 0, len(files))
	var total int64
	for _, file := range files {
		if file == nil {
			continue
		}
		name, err := safeArchiveEntryName(file.Name)
		if err != nil {
			return nil, err
		}
		size := int64(len(file.Data))
		if size > maxMarkdownArchiveEntryBytes {
			return nil, werrors.NewBadRequestError(fmt.Sprintf("文件过大：%s", name))
		}
		total += size
		if total > maxMarkdownArchiveTotalBytes {
			return nil, werrors.NewBadRequestError("文件夹内容超过大小上限")
		}
		data := file.Data
		entries = append(entries, markdownImportEntry{
			name: name,
			size: size,
			open: func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(data)), nil
			},
		})
	}

	markdownEntries := make([]markdownImportEntry, 0)
	for _, entry := range entries {
		if isMarkdownArchiveName(entry.name) {
			markdownEntries = append(markdownEntries, entry)
		}
	}
	if len(markdownEntries) == 0 {
		return nil, werrors.NewBadRequestError("文件夹中未找到 Markdown 文件")
	}

	tenantID, _ := ctx.Value(types.TenantIDContextKey).(uint64)
	fileSvc := s.resolveFileService(ctx, kb)
	lookup := newMarkdownArchiveLookup(entries)

	multimodal := enableMultimodel
	if multimodal == nil {
		enabled := true
		multimodal = &enabled
	}
	imageCache := make(map[string]string)
	imageHashes := make(map[string]string)
	groupCache := make(map[string]string)
	targetFolder = types.NormalizeKnowledgeFolderPath(targetFolder)

	result := &types.MarkdownArchiveImportResult{
		MarkdownCount: len(markdownEntries),
		Documents:     make([]types.MarkdownArchiveDocument, 0, len(markdownEntries)),
	}
	for _, entry := range markdownEntries {
		assetGroup := s.resolveImportGroup(ctx, kb.ID, tenantID,
			folderAssetGroup(entry.name, targetFolder), groupCache)
		doc, importErr := s.importMarkdownEntry(
			ctx, kb, entry, lookup, imageCache, imageHashes, fileSvc, tenantID,
			metadata, multimodal, tagIDs, channel, processOverrides, assetGroup, targetFolder,
		)
		if importErr != nil {
			message := importErr.Error()
			if dup, ok := importErr.(*types.DuplicateKnowledgeError); ok && dup.Knowledge != nil {
				message = fmt.Sprintf("文档已存在：%s", dup.Knowledge.FileName)
			}
			logger.Warnf(ctx, "[MarkdownFolder] import %s failed: %v", entry.name, importErr)
			result.Errors = append(result.Errors, types.MarkdownArchiveError{
				Entry:   entry.name,
				Message: message,
			})
			continue
		}
		result.Documents = append(result.Documents, *doc)
		result.ImagesImported += doc.ImagesImported
		result.ImagesSkipped += doc.ImagesSkipped
	}
	return result, nil
}

// resolveImportGroup maps a desired asset group to one that is unique within
// the KB. Existing groups get a -2/-3 suffix so a second import of the same
// folder stays distinguishable; the cache keeps one group stable within a
// single import even after its first assets are stored.
func (s *knowledgeService) resolveImportGroup(
	ctx context.Context, kbID string, tenantID uint64, desired string, cache map[string]string,
) string {
	desired = strings.TrimSpace(desired)
	if desired == "" {
		desired = "文件夹导入"
	}
	if cached, ok := cache[desired]; ok {
		return cached
	}
	resolved := desired
	if s.assetService != nil {
		unique, err := s.assetService.ResolveAssetGroup(ctx, kbID, tenantID, desired)
		if err != nil {
			logger.Warnf(ctx, "[MarkdownArchive] resolve asset group %q failed: %v", desired, err)
		} else {
			resolved = unique
		}
	}
	cache[desired] = resolved
	return resolved
}

// folderAssetGroup takes the picked folder root as the image group. A Markdown
// file that sits directly in the picked root uses the destination folder name;
// files without any folder context fall back to a generic label.
func folderAssetGroup(entryName, targetFolder string) string {
	name := strings.TrimPrefix(path.Clean(entryName), "./")
	if idx := strings.IndexByte(name, '/'); idx > 0 {
		return truncateUTF8(name[:idx], 128)
	}
	if targetFolder != "" {
		if base := path.Base(targetFolder); base != "" && base != "." && base != "/" {
			return truncateUTF8(base, 128)
		}
	}
	return "文件夹导入"
}

var wikiImageEmbedRE = regexp.MustCompile(`!\[\[([^\]]+)\]\]`)

// convertWikiImageEmbeds turns Obsidian-style image embeds into standard
// Markdown so the existing relative-image resolver can migrate them. Non-image
// wiki embeds are left untouched. Fenced code blocks and inline code spans are
// skipped so syntax examples are not rewritten or imported.
func convertWikiImageEmbeds(markdown string) string {
	lines := strings.Split(markdown, "\n")
	fenceMarker := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fenceMarker != "" {
			if strings.HasPrefix(trimmed, fenceMarker) {
				fenceMarker = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			fenceMarker = "```"
			continue
		}
		if strings.HasPrefix(trimmed, "~~~") {
			fenceMarker = "~~~"
			continue
		}
		parts := strings.Split(line, "`")
		for j := 0; j < len(parts); j += 2 {
			parts[j] = wikiImageEmbedRE.ReplaceAllStringFunc(parts[j], convertWikiImageMatch)
		}
		lines[i] = strings.Join(parts, "`")
	}
	return strings.Join(lines, "\n")
}

func convertWikiImageMatch(match string) string {
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(match, "![["), "]]"))
	target := inner
	alt := ""
	if idx := strings.IndexByte(inner, '|'); idx >= 0 {
		target = strings.TrimSpace(inner[:idx])
		alt = strings.TrimSpace(inner[idx+1:])
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(target)), ".")
	if _, ok := markdownArchiveImageExtensions[ext]; !ok {
		return match
	}
	if alt == "" {
		alt = strings.TrimSuffix(path.Base(target), path.Ext(target))
	}
	return "![" + alt + "](" + target + ")"
}

func markdownArchiveGroup(entries []markdownImportEntry, archiveName string) string {
	roots := make(map[string]struct{})
	for _, entry := range entries {
		name := strings.TrimPrefix(path.Clean(entry.name), "./")
		if idx := strings.IndexByte(name, '/'); idx > 0 {
			roots[name[:idx]] = struct{}{}
		} else {
			roots[""] = struct{}{}
		}
	}
	group := ""
	if len(roots) == 1 {
		for root := range roots {
			group = root
		}
	}
	if group == "" {
		group = strings.TrimSuffix(path.Base(archiveName), path.Ext(archiveName))
	}
	group = strings.TrimSpace(group)
	group = truncateUTF8(group, 128)
	return group
}

func (s *knowledgeService) importMarkdownEntry(ctx context.Context,
	kb *types.KnowledgeBase,
	entry markdownImportEntry,
	lookup *markdownArchiveLookup,
	imageCache map[string]string,
	imageHashes map[string]string,
	fileSvc interfaces.FileService,
	tenantID uint64,
	metadata map[string]string,
	enableMultimodel *bool,
	tagIDs []string,
	channel string,
	processOverrides *types.KnowledgeProcessOverrides,
	assetGroup string,
	folderPrefix string,
) (*types.MarkdownArchiveDocument, error) {
	source, err := entry.read(maxMarkdownArchiveMarkdownMax)
	if err != nil {
		return nil, err
	}
	mdDir := path.Dir(entry.name)
	if mdDir == "." {
		mdDir = ""
	}

	imported := make(map[string]struct{})
	skipped := make([]string, 0)
	skippedSet := make(map[string]struct{})
	recordSkip := func(reason string) {
		if len(skipped) >= maxMarkdownArchiveReasons {
			return
		}
		if _, exists := skippedSet[reason]; exists {
			return
		}
		skippedSet[reason] = struct{}{}
		skipped = append(skipped, reason)
	}

	rewritten := docparser.RewriteMarkdownImageTargets(convertWikiImageEmbeds(string(source)), func(target string) (string, bool) {
		resolved, local, reason := resolveArchiveImagePath(mdDir, target)
		if !local {
			recordSkip(target + "：" + reason)
			return "", false
		}
		imageEntry, matched, reason := lookup.find(mdDir, resolved)
		if imageEntry.open == nil {
			recordSkip(target + "：" + reason)
			return "", false
		}
		ext := strings.ToLower(path.Ext(matched))
		if _, ok := markdownArchiveImageExtensions[strings.TrimPrefix(ext, ".")]; !ok {
			recordSkip(target + "：不是支持的图片格式")
			return "", false
		}
		if cached, ok := imageCache[matched]; ok {
			imported[cached] = struct{}{}
			return cached, true
		}
		if len(imageCache) >= maxMarkdownArchiveImages {
			recordSkip(target + "：超过单次导入图片上限")
			return "", false
		}
		data, readErr := imageEntry.read(maxMarkdownArchiveImageBytes)
		if readErr != nil {
			recordSkip(target + "：图片读取失败")
			return "", false
		}
		if docparser.IsIconImage(data) {
			recordSkip(target + "：图片过小，按图标跳过")
			return "", false
		}
		contentHash := fmt.Sprintf("%x", md5.Sum(data))
		if cached, ok := imageHashes[contentHash]; ok {
			imageCache[matched] = cached
			imported[cached] = struct{}{}
			return cached, true
		}
		if len(imported) >= maxMarkdownArchiveImagesPerDocument {
			recordSkip(fmt.Sprintf("%s：超过单文档图片上限（%d）", target, maxMarkdownArchiveImagesPerDocument))
			return "", false
		}
		mimeType := mime.TypeByExtension(ext)
		if mimeType == "" {
			mimeType = http.DetectContentType(data)
		}
		fileName := uuid.New().String() + ext
		servingURL := ""
		if s.assetService != nil {
			asset, assetErr := s.assetService.ImportBytes(
				ctx, kb.ID, tenantID, data, path.Base(matched), assetGroup, target,
			)
			if assetErr != nil {
				recordSkip(target + "：图片保存失败")
				return "", false
			}
			servingURL = asset.Reference
		} else {
			var saveErr error
			servingURL, saveErr = fileSvc.SaveBytes(ctx, data, tenantID, fileName, false)
			if saveErr != nil {
				recordSkip(target + "：图片保存失败")
				return "", false
			}
		}
		imageCache[matched] = servingURL
		imageHashes[contentHash] = servingURL
		imported[servingURL] = struct{}{}
		return servingURL, true
	})

	fileName := path.Base(entry.name)
	header, err := multipartHeaderFromBytes(fileName, []byte(rewritten))
	if err != nil {
		return nil, err
	}
	customName := entry.name
	resultFolder := mdDir
	if folderPrefix != "" {
		customName = path.Join(folderPrefix, entry.name)
		resultFolder = path.Join(folderPrefix, mdDir)
		if resultFolder == "." {
			resultFolder = ""
		}
	}
	originalHash := fmt.Sprintf("%x", md5.Sum(source))
	knowledge, err := s.createKnowledgeFromFile(
		ctx, kb.ID, header, metadata, enableMultimodel, customName, tagIDs, channel, processOverrides, originalHash,
	)
	if err != nil {
		return nil, err
	}
	if s.assetService != nil {
		if _, bindErr := s.assetService.BindContent(ctx, kb.ID, knowledge.ID, rewritten); bindErr != nil {
			// Retry once, then surface the failure: unbound assets can be
			// reclaimed after the 24h grace while the body still references
			// them.
			if _, retryErr := s.assetService.BindContent(ctx, kb.ID, knowledge.ID, rewritten); retryErr != nil {
				logger.Warnf(ctx, "[MarkdownArchive] bind assets %s failed: %v", knowledge.ID, retryErr)
				recordSkip("图片绑定失败，可能被回收：" + retryErr.Error())
			}
		}
	}

	return &types.MarkdownArchiveDocument{
		Knowledge:      knowledge,
		FileName:       fileName,
		FolderPath:     resultFolder,
		ImagesImported: len(imported),
		ImagesSkipped:  len(skipped),
		SkippedReasons: skipped,
	}, nil
}

func indexMarkdownArchive(archive []byte) ([]markdownImportEntry, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, werrors.NewBadRequestError("文件不是有效的 zip 压缩包")
	}
	if len(reader.File) > maxMarkdownArchiveEntries {
		return nil, werrors.NewBadRequestError(
			fmt.Sprintf("压缩包条目超过上限（%d）", maxMarkdownArchiveEntries))
	}

	entries := make([]markdownImportEntry, 0, len(reader.File))
	var total int64
	for _, file := range reader.File {
		if file.FileInfo().IsDir() || strings.HasPrefix(file.Name, "__MACOSX/") {
			continue
		}
		name, err := safeArchiveEntryName(file.Name)
		if err != nil {
			return nil, err
		}
		size := file.FileInfo().Size()
		if size > maxMarkdownArchiveEntryBytes {
			return nil, werrors.NewBadRequestError(
				fmt.Sprintf("压缩包条目过大：%s", file.Name))
		}
		total += size
		if total > maxMarkdownArchiveTotalBytes {
			return nil, werrors.NewBadRequestError("压缩包解压后超过大小上限")
		}
		if file.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, werrors.NewBadRequestError(
				fmt.Sprintf("压缩包包含符号链接：%s", file.Name))
		}
		zipFile := file
		entries = append(entries, markdownImportEntry{
			name: name,
			size: size,
			open: zipFile.Open,
		})
	}
	return entries, nil
}

func safeArchiveEntryName(raw string) (string, error) {
	name := strings.ReplaceAll(raw, "\\", "/")
	name = path.Clean(name)
	if name == "." || name == "" || path.IsAbs(name) ||
		name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "../") ||
		strings.ContainsRune(name, 0) || strings.Contains(name, ":") {
		return "", werrors.NewBadRequestError(fmt.Sprintf("压缩包条目路径非法：%s", raw))
	}
	return name, nil
}

func isMarkdownArchiveName(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return !strings.HasPrefix(path.Base(name), ".")
	default:
		return false
	}
}

func resolveArchiveImagePath(mdDir, target string) (string, bool, string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", false, "图片地址为空"
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return "", false, "图片地址无效"
	}
	if parsed.Scheme != "" || parsed.Host != "" {
		return "", false, "不是本地相对路径"
	}
	decoded, err := url.PathUnescape(parsed.Path)
	if err != nil {
		decoded = parsed.Path
	}
	decoded = strings.ReplaceAll(decoded, "\\", "/")
	// Note-exporting tools often rewrite image targets to vault-absolute paths
	// such as "/考研/408/images/a.png". Inside an archive that is still a
	// local reference, so strip the leading slash and resolve against the zip
	// root; the lookup falls back to a unique suffix/base-name match.
	rootRelative := strings.HasPrefix(decoded, "/")
	if rootRelative {
		decoded = strings.TrimLeft(decoded, "/")
	}
	if decoded == "" {
		return "", false, "图片地址为空"
	}
	resolved := path.Clean(path.Join(mdDir, decoded))
	if rootRelative {
		resolved = path.Clean(decoded)
	}
	if resolved == "." || resolved == ".." || strings.HasPrefix(resolved, "../") || path.IsAbs(resolved) {
		return "", false, "路径越出压缩包目录"
	}
	return resolved, true, ""
}

type markdownArchiveLookup struct {
	exact    map[string]markdownImportEntry
	folded   map[string]markdownImportEntry
	bySuffix map[string][]string
	byBase   map[string][]string
}

func newMarkdownArchiveLookup(entries []markdownImportEntry) *markdownArchiveLookup {
	lookup := &markdownArchiveLookup{
		exact:    make(map[string]markdownImportEntry, len(entries)),
		folded:   make(map[string]markdownImportEntry, len(entries)),
		bySuffix: make(map[string][]string, len(entries)),
		byBase:   make(map[string][]string, len(entries)),
	}
	for _, entry := range entries {
		lookup.exact[entry.name] = entry
		key := strings.ToLower(entry.name)
		if _, exists := lookup.folded[key]; !exists {
			lookup.folded[key] = entry
		}
		lookup.byBase[strings.ToLower(path.Base(entry.name))] = append(
			lookup.byBase[strings.ToLower(path.Base(entry.name))], key)
		segments := strings.Split(key, "/")
		for i := 1; i < len(segments); i++ {
			suffix := strings.Join(segments[i:], "/")
			lookup.bySuffix[suffix] = append(lookup.bySuffix[suffix], key)
		}
	}
	return lookup
}

// find resolves an image reference against the archive. Exported notes often
// keep Markdown in one folder and images in a sibling or root-level folder, so
// after the Markdown directory and the archive root it falls back to a unique
// path-suffix or file-name match. Ambiguous matches are skipped, never guessed.
func (l *markdownArchiveLookup) find(mdDir, target string) (markdownImportEntry, string, string) {
	candidates := []string{path.Clean(path.Join(mdDir, target))}
	if root := path.Clean(target); root != candidates[0] {
		candidates = append(candidates, root)
	}
	for _, candidate := range candidates {
		if file, ok := l.exact[candidate]; ok {
			return file, candidate, ""
		}
		key := strings.ToLower(candidate)
		if file, ok := l.folded[key]; ok {
			return file, key, ""
		}
	}
	for _, candidate := range candidates {
		matches := l.bySuffix[strings.ToLower(candidate)]
		switch len(matches) {
		case 1:
			return l.folded[matches[0]], matches[0], ""
		case 0:
		default:
			return markdownImportEntry{}, "", "同名图片存在多个目录，无法确定"
		}
	}
	matches := l.byBase[strings.ToLower(path.Base(target))]
	switch len(matches) {
	case 1:
		return l.folded[matches[0]], matches[0], ""
	case 0:
		return markdownImportEntry{}, "", "压缩包内不存在"
	default:
		return markdownImportEntry{}, "", "同名图片存在多个目录，无法确定"
	}
}

func readUploadedFile(file *multipart.FileHeader, max int64) ([]byte, error) {
	if file == nil {
		return nil, werrors.NewBadRequestError("缺少上传文件")
	}
	rc, err := file.Open()
	if err != nil {
		return nil, werrors.NewBadRequestError("读取上传文件失败")
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, max+1))
	if err != nil {
		return nil, werrors.NewBadRequestError("读取上传文件失败")
	}
	if int64(len(data)) > max {
		return nil, werrors.NewBadRequestError("上传文件超过大小上限")
	}
	return data, nil
}

func multipartHeaderFromBytes(fileName string, content []byte) (*multipart.FileHeader, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(content); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	reader := multipart.NewReader(&body, writer.Boundary())
	form, err := reader.ReadForm(int64(len(content)) + 1<<20)
	if err != nil {
		return nil, err
	}
	files := form.File["file"]
	if len(files) == 0 {
		return nil, fmt.Errorf("multipart file header missing")
	}
	return files[0], nil
}
