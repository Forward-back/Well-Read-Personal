package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"gaze/internal/agent/tools"
	"gaze/internal/models/chat"
	"gaze/internal/sandbox"
	"gaze/internal/types"
	"gaze/internal/types/interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeAgentKnowledgeBaseService struct {
	interfaces.KnowledgeBaseService
	kb *types.KnowledgeBase
}

func (s *fakeAgentKnowledgeBaseService) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	if s.kb == nil {
		return nil, errors.New("knowledge base not found")
	}
	return s.kb, nil
}

type fakeAgentKnowledgeService struct {
	interfaces.KnowledgeService
	knowledges []*types.Knowledge
	lastFilter types.KnowledgeListFilter
	lastTenant uint64
}

type fakeAgentChatModel struct {
	lastToolNames []string
}

func (*fakeAgentChatModel) Chat(context.Context, []chat.Message, *chat.ChatOptions) (*types.ChatResponse, error) {
	return &types.ChatResponse{}, nil
}

func (m *fakeAgentChatModel) ChatStream(
	_ context.Context, _ []chat.Message, opts *chat.ChatOptions,
) (<-chan types.StreamResponse, error) {
	m.lastToolNames = nil
	if opts != nil {
		for _, tool := range opts.Tools {
			m.lastToolNames = append(m.lastToolNames, tool.Function.Name)
		}
	}

	ch := make(chan types.StreamResponse, 1)
	ch <- types.StreamResponse{
		ResponseType: types.ResponseTypeAnswer,
		Content:      "ok",
		Done:         true,
		FinishReason: "stop",
	}
	close(ch)
	return ch, nil
}

func (*fakeAgentChatModel) GetModelName() string { return "fake-chat" }
func (*fakeAgentChatModel) GetModelID() string   { return "fake-chat-id" }

type stubSessionFileStore struct{}

func (stubSessionFileStore) EnsureSessionDir(context.Context, string, string) error { return nil }
func (stubSessionFileStore) ListSessionFiles(context.Context, string, string) ([]sandbox.RemoteDirEntry, error) {
	return nil, nil
}

func (stubSessionFileStore) StatSessionFile(context.Context, string, string) (*sandbox.RemoteStatEntry, error) {
	return nil, nil
}

func (stubSessionFileStore) ReadSessionFile(context.Context, string, string) ([]byte, error) {
	return nil, nil
}

func (stubSessionFileStore) WriteSessionInputFile(context.Context, string, string, []byte) error {
	return nil
}
func (stubSessionFileStore) WriteSessionWorkspaceFile(context.Context, string, string, []byte) error {
	return nil
}
func (stubSessionFileStore) WriteSessionWorkspaceFiles(context.Context, string, []sandbox.SessionWorkspaceFile) error {
	return nil
}
func (stubSessionFileStore) RemoveSessionInputPath(context.Context, string, string) error { return nil }

func (s *fakeAgentKnowledgeService) ListPagedKnowledgeByKnowledgeBaseID(
	ctx context.Context,
	_ string,
	page *types.Pagination,
	filter types.KnowledgeListFilter,
) (*types.PageResult, error) {
	s.lastFilter = filter
	s.lastTenant, _ = types.TenantIDFromContext(ctx)

	filtered := make([]*types.Knowledge, 0, len(s.knowledges))
	for _, knowledge := range s.knowledges {
		if len(filter.ParseStatuses) > 0 {
			allowed := make(map[string]bool, len(filter.ParseStatuses))
			for _, st := range filter.ParseStatuses {
				allowed[st] = true
			}
			if !allowed[knowledge.ParseStatus] {
				continue
			}
		}
		filtered = append(filtered, knowledge)
	}
	return types.NewPageResult(int64(len(filtered)), page, filtered), nil
}

func toolRegistered(registry *tools.ToolRegistry, name string) bool {
	_, err := registry.GetTool(name)
	return err == nil
}

func toolOffered(names []string, name string) bool {
	for _, got := range names {
		if got == name {
			return true
		}
	}
	return false
}

func TestSkillToolsFollowSkillsEnabled(t *testing.T) {
	t.Run("skills disabled: initializeSkillsManager registers no skill tools or shell", func(t *testing.T) {
		registry := tools.NewToolRegistry()
		svc := &agentService{
			sandboxResolver: stubSandboxResolver{
				mgr: &capableManager{typ: sandbox.SandboxTypeDocker, shell: &stubShellExecutor{}},
			},
		}
		ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))

		_, err := svc.initializeSkillsManager(ctx, "sess-1", &types.AgentConfig{
			SandboxConfigID: "cfg-remote",
			SkillsEnabled:   false,
			AllowedTools:    []string{tools.ToolShellExec},
		}, registry)

		require.NoError(t, err)
		require.False(t, toolRegistered(registry, tools.LegacyToolReadSkill))
		require.False(t, toolRegistered(registry, tools.LegacyToolExecuteSkillScript))
		require.False(t, toolRegistered(registry, tools.ToolShellExec),
			"shell_exec is registered by registerSandboxShellIfAllowed, not initializeSkillsManager")
	})

	t.Run("skills enabled: skill tools without shell", func(t *testing.T) {
		registry := tools.NewToolRegistry()
		svc := &agentService{
			sandboxResolver: stubSandboxResolver{
				mgr: &capableManager{typ: sandbox.SandboxTypeDocker, shell: &stubShellExecutor{}},
			},
		}
		ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))

		_, err := svc.initializeSkillsManager(ctx, "sess-1", &types.AgentConfig{
			SandboxConfigID: "cfg-remote",
			SkillsEnabled:   true,
			SkillDirs:       []string{t.TempDir()},
		}, registry)

		require.NoError(t, err)
		require.True(t, toolRegistered(registry, tools.ToolReadFile))
		require.False(t, toolRegistered(registry, tools.LegacyToolReadSkill))
		require.False(t, toolRegistered(registry, tools.LegacyToolExecuteSkillScript))
		require.False(t, toolRegistered(registry, tools.ToolShellExec),
			"shell_exec is registered separately from the skills manager")
	})
}

func TestGetKnowledgeBaseInfos_SharedKnowledgeBaseUsesSourceTenant(t *testing.T) {
	const (
		receiverTenantID = uint64(7)
		sourceTenantID   = uint64(42)
	)
	now := time.Now()
	knowledgeService := &fakeAgentKnowledgeService{
		knowledges: []*types.Knowledge{
			{
				ID:              "shared-doc",
				KnowledgeBaseID: "shared-kb",
				Title:           "shared document",
				ParseStatus:     types.ParseStatusCompleted,
				CreatedAt:       now,
			},
		},
	}
	service := &agentService{
		knowledgeBaseService: &fakeAgentKnowledgeBaseService{
			kb: &types.KnowledgeBase{
				ID:       "shared-kb",
				Name:     "Shared KB",
				Type:     types.KnowledgeBaseTypeDocument,
				TenantID: sourceTenantID,
			},
		},
		knowledgeService: knowledgeService,
	}
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, receiverTenantID)

	infos, err := service.getKnowledgeBaseInfos(ctx, []string{"shared-kb"}, map[string]uint64{"shared-kb": sourceTenantID})

	require.NoError(t, err)
	require.Len(t, infos, 1)
	assert.Equal(t, 1, infos[0].DocCount)
	require.Len(t, infos[0].RecentDocs, 1)
	assert.Equal(t, "shared-doc", infos[0].RecentDocs[0].KnowledgeID)
	assert.Equal(t, sourceTenantID, knowledgeService.lastTenant)
}

func TestGetKnowledgeBaseInfos_ExcludesUnprocessedDocuments(t *testing.T) {
	now := time.Now()
	knowledgeService := &fakeAgentKnowledgeService{
		knowledges: []*types.Knowledge{
			{
				ID:              "doc-processing",
				KnowledgeBaseID: "kb-1",
				Title:           "still parsing",
				FileName:        "processing.pdf",
				FileType:        "pdf",
				ParseStatus:     types.ParseStatusProcessing,
				CreatedAt:       now,
			},
			{
				ID:              "doc-completed",
				KnowledgeBaseID: "kb-1",
				Title:           "ready document",
				FileName:        "ready.pdf",
				FileType:        "pdf",
				ParseStatus:     types.ParseStatusCompleted,
				CreatedAt:       now.Add(-time.Minute),
			},
		},
	}
	service := &agentService{
		knowledgeBaseService: &fakeAgentKnowledgeBaseService{
			kb: &types.KnowledgeBase{
				ID:       "kb-1",
				Name:     "KB",
				Type:     types.KnowledgeBaseTypeDocument,
				TenantID: 1,
			},
		},
		knowledgeService: knowledgeService,
	}

	infos, err := service.getKnowledgeBaseInfos(context.Background(), []string{"kb-1"}, nil)

	require.NoError(t, err)
	require.Len(t, infos, 1)
	assert.Equal(t, []string{types.ParseStatusCompleted}, knowledgeService.lastFilter.ParseStatuses)
	assert.Equal(t, 1, infos[0].DocCount)
	require.Len(t, infos[0].RecentDocs, 1)
	assert.Equal(t, "doc-completed", infos[0].RecentDocs[0].KnowledgeID)
}

func TestValidateConfigMaxIterationsUnlimited(t *testing.T) {
	s := &agentService{}

	unlimited := &types.AgentConfig{MaxIterations: -1}
	require.NoError(t, s.ValidateConfig(unlimited))
	assert.Equal(t, types.UnlimitedMaxIterations, unlimited.MaxIterations)

	normalized := &types.AgentConfig{MaxIterations: -9}
	require.NoError(t, s.ValidateConfig(normalized))
	assert.Equal(t, types.UnlimitedMaxIterations, normalized.MaxIterations)

	unset := &types.AgentConfig{}
	require.NoError(t, s.ValidateConfig(unset))
	assert.Equal(t, 5, unset.MaxIterations)

	tooHigh := &types.AgentConfig{MaxIterations: MAX_ITERATIONS + 1}
	require.Error(t, s.ValidateConfig(tooHigh))
}
