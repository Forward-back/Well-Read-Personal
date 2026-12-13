package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"strings"
	"testing"

	"gaze/internal/types"
	"github.com/stretchr/testify/require"
)

type archiveFileServiceStub struct {
	savedDocs map[string]string
	savedURLs []string
}

func (s *archiveFileServiceStub) CheckConnectivity(context.Context) error { return nil }

func (s *archiveFileServiceStub) SaveFile(
	_ context.Context, file *multipart.FileHeader, _ uint64, knowledgeID string,
) (string, error) {
	f, err := file.Open()
	if err != nil {
		return "", err
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	if s.savedDocs == nil {
		s.savedDocs = make(map[string]string)
	}
	s.savedDocs[knowledgeID] = string(content)
	return "stored/" + knowledgeID, nil
}

func (s *archiveFileServiceStub) SaveBytes(
	_ context.Context, _ []byte, _ uint64, fileName string, _ bool,
) (string, error) {
	url := "local://images/" + fileName
	s.savedURLs = append(s.savedURLs, url)
	return url, nil
}

func (s *archiveFileServiceStub) GetFile(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not implemented")
}

func (s *archiveFileServiceStub) GetFileURL(context.Context, string) (string, error) {
	return "", errors.New("not implemented")
}

func (s *archiveFileServiceStub) DeleteFile(context.Context, string) error { return nil }

func (s *archiveFileServiceStub) CopyFile(context.Context, string, uint64, string) (string, error) {
	return "", errors.New("not implemented")
}

func newMarkdownArchiveTestService(t *testing.T) (*knowledgeService, *archiveFileServiceStub, *createKnowledgeTaskEnqueuerStub) {
	t.Helper()
	fileSvc := &archiveFileServiceStub{}
	task := &createKnowledgeTaskEnqueuerStub{}
	return &knowledgeService{
		repo:      &createKnowledgeFileRepoStub{},
		kbService: &createKnowledgeFileKBServiceStub{kb: &types.KnowledgeBase{ID: "kb-1"}},
		fileSvc:   fileSvc,
		task:      task,
	}, fileSvc, task
}

func buildZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for name, content := range files {
		entry, err := writer.Create(name)
		require.NoError(t, err)
		_, err = entry.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	return buf.Bytes()
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 120))
	for x := 0; x < 120; x++ {
		for y := 0; y < 120; y++ {
			img.Set(x, y, color.RGBA{R: 10, G: 120, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestCreateKnowledgeFromMarkdownArchiveImportsEachMarkdown(t *testing.T) {
	archive := buildZip(t, map[string][]byte{
		"guide/intro.md":     []byte("# Intro\n\n![arch](images/a.png)\n\n![remote](https://example.com/x.png)"),
		"guide/images/a.png": testPNG(t),
		"other/b.md":         []byte("![shared](../guide/images/a.png)"),
		"guide/skip.txt":     []byte("ignored"),
	})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, fileSvc, task := newMarkdownArchiveTestService(t)
	result, err := svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.NoError(t, err)
	require.Equal(t, 2, result.MarkdownCount)
	require.Len(t, result.Documents, 2)
	require.Empty(t, result.Errors)
	require.Equal(t, 2, result.ImagesImported)
	require.Equal(t, 1, result.ImagesSkipped)
	require.Len(t, fileSvc.savedURLs, 1, "same zip image should be stored once")
	require.Equal(t, 2, task.calls)

	for _, doc := range result.Documents {
		saved := fileSvc.savedDocs[doc.Knowledge.ID]
		require.Contains(t, saved, "local://images/")
		require.NotContains(t, saved, "images/a.png")
		require.NotContains(t, saved, "https://example.com/x.png")
	}
	first := ""
	for _, doc := range result.Documents {
		if doc.FileName == "intro.md" {
			first = fileSvc.savedDocs[doc.Knowledge.ID]
		}
	}
	require.Contains(t, first, "remote", "skipped image should keep alt text")
}

func TestCreateKnowledgeFromMarkdownArchiveResolvesImagesOutsideMarkdownDir(t *testing.T) {
	archive := buildZip(t, map[string][]byte{
		"二、物理层/2.1 概述.md":     []byte("![a](粘贴图片/a.png)"),
		"粘贴图片/a.png":          testPNG(t),
		"guide/b.md":          []byte("![c](images/c.png)"),
		"assets/images/c.png": testPNG(t),
	})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, fileSvc, _ := newMarkdownArchiveTestService(t)
	result, err := svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	require.Equal(t, 2, result.ImagesImported)
	require.Equal(t, 0, result.ImagesSkipped)
	require.Len(t, fileSvc.savedURLs, 1, "identical test PNG bytes share one stored image")
	for _, doc := range result.Documents {
		require.Contains(t, fileSvc.savedDocs[doc.Knowledge.ID], "local://images/")
	}
}

func TestCreateKnowledgeFromMarkdownArchiveSkipsAmbiguousImageMatches(t *testing.T) {
	archive := buildZip(t, map[string][]byte{
		"guide/b.md":     []byte("![x](images/x.png)"),
		"a/images/x.png": testPNG(t),
		"b/images/x.png": testPNG(t),
	})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, _, _ := newMarkdownArchiveTestService(t)
	result, err := svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.NoError(t, err)
	require.Equal(t, 0, result.ImagesImported)
	require.Equal(t, 1, result.ImagesSkipped)
	require.Len(t, result.Documents, 1)
	require.Contains(t, strings.Join(result.Documents[0].SkippedReasons, "\n"), "多个目录")
}

func TestCreateKnowledgeFromMarkdownArchiveResolvesVaultAbsoluteImagePaths(t *testing.T) {
	archive := buildZip(t, map[string][]byte{
		"二、物理层/2.1 概述.md": []byte("![a](/考研/408/计算机网络/images/a.png)"),
		"images/a.png":    testPNG(t),
	})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, _, _ := newMarkdownArchiveTestService(t)
	result, err := svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	require.Equal(t, 1, result.ImagesImported)
	require.Equal(t, 0, result.ImagesSkipped)
}

func TestCreateKnowledgeFromMarkdownArchiveDedupesIdenticalImageBytes(t *testing.T) {
	image := testPNG(t)
	archive := buildZip(t, map[string][]byte{
		"a.md":    []byte("![x](x/a.png)"),
		"b.md":    []byte("![x](y/a.png)"),
		"x/a.png": image,
		"y/a.png": image,
	})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, fileSvc, _ := newMarkdownArchiveTestService(t)
	result, err := svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	require.Equal(t, 2, result.ImagesImported)
	require.Len(t, fileSvc.savedURLs, 1, "identical bytes under different paths share one stored image")
}

func TestCreateKnowledgeFromMarkdownArchiveRejectsTraversal(t *testing.T) {
	archive := buildZip(t, map[string][]byte{
		"../evil.md": []byte("# evil"),
	})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, _, _ := newMarkdownArchiveTestService(t)
	_, err = svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "路径非法"))
}

func TestCreateKnowledgeFromMarkdownArchiveRequiresMarkdown(t *testing.T) {
	archive := buildZip(t, map[string][]byte{"readme.txt": []byte("no md")})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, _, _ := newMarkdownArchiveTestService(t)
	_, err = svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.Error(t, err)
	require.Contains(t, err.Error(), "未找到 Markdown")
}

type archiveAssetServiceStub struct {
	importedGroups   []string
	importedPaths    []string
	boundContent     string
	bindContentCalls int
}

func (s *archiveAssetServiceStub) Upload(
	context.Context, string, uint64, *multipart.FileHeader,
) (*types.KnowledgeAssetUploadResult, error) {
	return nil, errors.New("not implemented")
}

func (s *archiveAssetServiceStub) ImportBytes(
	_ context.Context, kbID string, _ uint64, _ []byte,
	originalName, assetGroup, originalPath string,
) (*types.KnowledgeAssetUploadResult, error) {
	s.importedGroups = append(s.importedGroups, assetGroup)
	s.importedPaths = append(s.importedPaths, originalPath)
	return &types.KnowledgeAssetUploadResult{
		Reference:    "resource://stub/" + originalName,
		MimeType:     "image/png",
		Size:         1,
		OriginalName: originalName,
		AssetGroup:   assetGroup,
	}, nil
}

func (s *archiveAssetServiceStub) CloneResourceForKB(context.Context, string, string, uint64) (string, error) {
	return "", errors.New("not implemented")
}

func (s *archiveAssetServiceStub) ResolveAssetGroup(
	_ context.Context, _ string, _ uint64, desired string,
) (string, error) {
	return desired, nil
}

func (s *archiveAssetServiceStub) BindContent(
	_ context.Context, _, _, content string,
) (int, error) {
	s.bindContentCalls++
	s.boundContent = content
	return 1, nil
}

func TestCreateKnowledgeFromMarkdownArchiveImportsThroughAssetService(t *testing.T) {
	archive := buildZip(t, map[string][]byte{
		"guide/intro.md":     []byte("![arch](images/a.png)"),
		"guide/images/a.png": testPNG(t),
	})
	header, err := multipartHeaderFromBytes("docs.zip", archive)
	require.NoError(t, err)

	svc, fileSvc, _ := newMarkdownArchiveTestService(t)
	assets := &archiveAssetServiceStub{}
	svc.assetService = assets
	result, err := svc.CreateKnowledgeFromMarkdownArchive(
		newCreateKnowledgeFileContext(), "kb-1", header, nil, nil, nil, "", nil,
	)
	require.NoError(t, err)
	require.Equal(t, 1, result.ImagesImported)
	require.Empty(t, fileSvc.savedURLs, "asset service owns the import path")
	require.Equal(t, []string{"images/a.png"}, assets.importedPaths)
	require.Len(t, assets.importedGroups, 1)
	require.NotEmpty(t, assets.importedGroups[0])
	require.Equal(t, 1, assets.bindContentCalls)
	require.Contains(t, assets.boundContent, "resource://stub/")
}

func folderImportFile(name string, data []byte) *types.MarkdownFolderImportFile {
	return &types.MarkdownFolderImportFile{Name: name, Data: data}
}

func TestCreateKnowledgeFromMarkdownFolderImportsReferencedImages(t *testing.T) {
	files := []*types.MarkdownFolderImportFile{
		folderImportFile("Notes/a.md", []byte("![x](images/a.png)")),
		folderImportFile("Notes/images/a.png", testPNG(t)),
		folderImportFile("Notes/b.md", []byte("![x](assets/b.png)")),
		folderImportFile("Notes/assets/b.png", testPNG(t)),
		folderImportFile("Notes/c.md", []byte("![x](c.png)")),
		folderImportFile("Notes/c.png", testPNG(t)),
		folderImportFile("Notes/d.md", []byte("![x](/Notes/scattered/e.png)")),
		folderImportFile("Notes/scattered/e.png", testPNG(t)),
		folderImportFile("Notes/unused.png", testPNG(t)),
		folderImportFile("Notes/skip.txt", []byte("ignored")),
	}

	svc, fileSvc, _ := newMarkdownArchiveTestService(t)
	assets := &archiveAssetServiceStub{}
	svc.assetService = assets

	result, err := svc.CreateKnowledgeFromMarkdownFolder(
		newCreateKnowledgeFileContext(), "kb-1", files, nil, nil, nil, "", nil, "dest",
	)
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	require.Equal(t, 4, result.MarkdownCount)
	require.Len(t, result.Documents, 4)
	require.Equal(t, 4, result.ImagesImported)
	require.Equal(t, 0, result.ImagesSkipped)
	require.Empty(t, fileSvc.savedURLs, "asset service owns the import path")

	for _, doc := range result.Documents {
		require.Equal(t, "dest/Notes", doc.FolderPath)
		require.Contains(t, assets.boundContent, "resource://stub/")
		saved := fileSvc.savedDocs[doc.Knowledge.ID]
		require.NotContains(t, saved, "images/")
		require.NotContains(t, saved, "assets/")
		require.NotContains(t, saved, "scattered/")
	}
	groups := map[string]struct{}{}
	for _, group := range assets.importedGroups {
		groups[group] = struct{}{}
	}
	require.Equal(t, map[string]struct{}{"Notes": {}}, groups)
}

func TestCreateKnowledgeFromMarkdownFolderRequiresMarkdown(t *testing.T) {
	svc, _, _ := newMarkdownArchiveTestService(t)
	_, err := svc.CreateKnowledgeFromMarkdownFolder(
		newCreateKnowledgeFileContext(), "kb-1",
		[]*types.MarkdownFolderImportFile{folderImportFile("Notes/a.png", testPNG(t))},
		nil, nil, nil, "", nil, "",
	)
	require.Error(t, err)
	require.Contains(t, err.Error(), "未找到 Markdown")
}

func TestCreateKnowledgeFromMarkdownFolderRejectsTraversal(t *testing.T) {
	svc, _, _ := newMarkdownArchiveTestService(t)
	_, err := svc.CreateKnowledgeFromMarkdownFolder(
		newCreateKnowledgeFileContext(), "kb-1",
		[]*types.MarkdownFolderImportFile{folderImportFile("../evil.md", []byte("# evil"))},
		nil, nil, nil, "", nil, "",
	)
	require.Error(t, err)
	require.Contains(t, err.Error(), "路径非法")
}

func TestFolderAssetGroupUsesPickedRoot(t *testing.T) {
	require.Equal(t, "Notes", folderAssetGroup("Notes/sub/a.md", "dest"))
	require.Equal(t, "dest", folderAssetGroup("a.md", "dest"))
	require.Equal(t, "文件夹导入", folderAssetGroup("a.md", ""))
}
