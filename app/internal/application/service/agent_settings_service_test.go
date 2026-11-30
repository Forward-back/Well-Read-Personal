package service

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gaze/internal/types"
	"gaze/internal/types/interfaces"
)

type stubAgentSettingsRepo struct {
	settings *types.AgentSettings
}

func (r *stubAgentSettingsRepo) Get(context.Context, string) (*types.AgentSettings, error) {
	if r.settings == nil {
		return nil, nil
	}
	copied := *r.settings
	return &copied, nil
}

func (r *stubAgentSettingsRepo) Upsert(_ context.Context, settings *types.AgentSettings) error {
	copied := *settings
	r.settings = &copied
	return nil
}

func (r *stubAgentSettingsRepo) Delete(context.Context, string) error {
	r.settings = nil
	return nil
}

type stubAgentSettingsUserRepo struct {
	interfaces.UserRepository
	username string
}

func (r *stubAgentSettingsUserRepo) GetUserByID(context.Context, string) (*types.User, error) {
	return &types.User{ID: "user-1", Username: r.username}, nil
}

func newAgentSettingsServiceForTest() (*agentSettingsService, *stubAgentSettingsRepo) {
	repo := &stubAgentSettingsRepo{}
	svc := &agentSettingsService{
		repo:     repo,
		userRepo: &stubAgentSettingsUserRepo{username: "Forward"},
	}
	return svc, repo
}

func TestAgentSettingsGetReturnsDefaults(t *testing.T) {
	svc, _ := newAgentSettingsServiceForTest()
	view, err := svc.Get(context.Background(), 1, "user-1")
	require.NoError(t, err)
	assert.Equal(t, types.AgentReplyStyleDefault, view.ReplyStyle)
	assert.Equal(t, "Forward", view.Username)
	assert.Len(t, view.Styles, len(types.AgentReplyStyles))
	for _, style := range view.Styles {
		assert.False(t, style.Customized)
	}
}

func TestAgentSettingsUpdateValidatesFields(t *testing.T) {
	svc, _ := newAgentSettingsServiceForTest()
	ctx := context.Background()

	_, err := svc.Update(ctx, 1, "user-1", &types.UpdateAgentSettingsRequest{
		AgentName: strings.Repeat("名", types.AgentSettingsNameMaxRunes+1),
	})
	assert.Error(t, err)

	_, err = svc.Update(ctx, 1, "user-1", &types.UpdateAgentSettingsRequest{ReplyStyle: "bogus"})
	assert.Error(t, err)

	_, err = svc.Update(ctx, 1, "user-1", &types.UpdateAgentSettingsRequest{
		GlobalInstruction: strings.Repeat("指", types.AgentSettingsInstructionMax+1),
	})
	assert.Error(t, err)

	_, err = svc.Update(ctx, 1, "user-1", &types.UpdateAgentSettingsRequest{
		Persona: strings.Repeat("角", types.AgentSettingsPersonaMax+1),
	})
	assert.Error(t, err)
}

func TestAgentSettingsUpdateNormalizesAndPreservesStyleOverrides(t *testing.T) {
	svc, repo := newAgentSettingsServiceForTest()
	ctx := context.Background()
	require.NoError(t, svc.repo.Upsert(ctx, &types.AgentSettings{
		UserID:   "user-1",
		TenantID: 1,
		StylePrompts: types.AgentStylePrompts{
			types.AgentReplyStyleCandid: "更直接。",
		},
	}))

	view, err := svc.Update(ctx, 1, "user-1", &types.UpdateAgentSettingsRequest{
		Nickname:          "  小前  ",
		AgentName:         " 小阅 ",
		ReplyStyle:        "  ",
		GlobalInstruction: "  先给结论  ",
		Persona:           "",
	})
	require.NoError(t, err)
	assert.Equal(t, "小前", view.Nickname)
	assert.Equal(t, "小阅", view.AgentName)
	assert.Equal(t, types.AgentReplyStyleDefault, view.ReplyStyle)
	assert.Equal(t, "先给结论", view.GlobalInstruction)
	assert.Equal(t, "更直接。", repo.settings.StylePrompts[types.AgentReplyStyleCandid])
}

func TestAgentSettingsStylePromptLifecycle(t *testing.T) {
	svc, _ := newAgentSettingsServiceForTest()
	ctx := context.Background()

	_, err := svc.SetStylePrompt(ctx, 1, "user-1", types.AgentReplyStyleDefault, "x")
	assert.Error(t, err)
	_, err = svc.SetStylePrompt(ctx, 1, "user-1", "bogus", "x")
	assert.Error(t, err)
	_, err = svc.SetStylePrompt(ctx, 1, "user-1", types.AgentReplyStyleFriendly, "   ")
	assert.Error(t, err)
	_, err = svc.SetStylePrompt(ctx, 1, "user-1", types.AgentReplyStyleFriendly,
		strings.Repeat("风", types.AgentSettingsStylePromptMax+1))
	assert.Error(t, err)

	view, err := svc.SetStylePrompt(ctx, 1, "user-1", types.AgentReplyStyleFriendly, "温柔一点。")
	require.NoError(t, err)
	assert.True(t, findStyle(t, view, types.AgentReplyStyleFriendly).Customized)
	assert.Equal(t, "温柔一点。", findStyle(t, view, types.AgentReplyStyleFriendly).EffectivePrompt)

	view, err = svc.ResetStylePrompt(ctx, 1, "user-1", types.AgentReplyStyleFriendly)
	require.NoError(t, err)
	assert.False(t, findStyle(t, view, types.AgentReplyStyleFriendly).Customized)
}

func TestAgentSettingsResetRestoresDefaults(t *testing.T) {
	svc, _ := newAgentSettingsServiceForTest()
	ctx := context.Background()
	_, err := svc.Update(ctx, 1, "user-1", &types.UpdateAgentSettingsRequest{
		Nickname:   "小前",
		AgentName:  "小阅",
		ReplyStyle: types.AgentReplyStyleCandid,
	})
	require.NoError(t, err)

	view, err := svc.Reset(ctx, 1, "user-1")
	require.NoError(t, err)
	assert.Empty(t, view.Nickname)
	assert.Empty(t, view.AgentName)
	assert.Equal(t, types.AgentReplyStyleDefault, view.ReplyStyle)
}

func TestAgentSettingsBuildPromptUsesSavedValues(t *testing.T) {
	svc, _ := newAgentSettingsServiceForTest()
	ctx := context.Background()
	_, err := svc.Update(ctx, 1, "user-1", &types.UpdateAgentSettingsRequest{
		Nickname:          "小前",
		AgentName:         "小阅",
		ReplyStyle:        types.AgentReplyStyleEfficient,
		GlobalInstruction: "先给结论。",
	})
	require.NoError(t, err)

	prompt, err := svc.BuildAgentSystemPrompt(ctx, 1, "user-1")
	require.NoError(t, err)
	assert.Contains(t, prompt, "名为「小阅」")
	assert.Contains(t, prompt, "称呼其为「小前」")
	assert.Contains(t, prompt, "先给结论。")
	assert.Contains(t, prompt, "## 回复风格")
}

func TestAgentSettingsBuildPromptFallsBackToUsername(t *testing.T) {
	svc, _ := newAgentSettingsServiceForTest()
	prompt, err := svc.BuildAgentSystemPrompt(context.Background(), 1, "user-1")
	require.NoError(t, err)
	assert.Contains(t, prompt, "称呼其为「Forward」")
	assert.Contains(t, prompt, "名为「Gaze」")
}

func findStyle(t *testing.T, view *types.AgentSettingsView, key string) types.AgentStyleView {
	t.Helper()
	for _, style := range view.Styles {
		if style.Key == key {
			return style
		}
	}
	t.Fatalf("style %s missing", key)
	return types.AgentStyleView{}
}
