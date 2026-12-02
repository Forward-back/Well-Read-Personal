package agenthome

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPlanLifecycle(t *testing.T) {
	home, err := New(t.TempDir())
	require.NoError(t, err)
	path, err := home.EnsurePlan("ws_1", "session-1", "plan-1", "计划", "draft", 1)
	require.NoError(t, err)
	require.Equal(t, "plans/ws_1/session-1/plan-1/plan.md", path)
	require.NoError(t, home.WritePlan("ws_1", "session-1", "plan-1", "- [ ] 第一步"))
	content, err := home.ReadPlan("ws_1", "session-1", "plan-1")
	require.NoError(t, err)
	require.Equal(t, "- [ ] 第一步", content)
	require.NoError(t, home.SnapshotRevision("ws_1", "session-1", "plan-1", content, 1))
	revision, err := home.ReadRevision("ws_1", "session-1", "plan-1", 1)
	require.NoError(t, err)
	require.Equal(t, content, revision)
	require.NoError(t, home.DeletePlan("ws_1", "session-1", "plan-1"))
	_, err = home.ReadPlan("ws_1", "session-1", "plan-1")
	require.Error(t, err)
}

func TestPlanPathRejectsTraversal(t *testing.T) {
	home, err := New(t.TempDir())
	require.NoError(t, err)
	_, err = home.PlanDir("../escape", "session", "plan")
	require.Error(t, err)
	_, err = home.PlanDir("ws_1", "session/../x", "plan")
	require.Error(t, err)
	_, err = home.PlanDir("ws_1", "session", filepath.Join("..", "plan"))
	require.Error(t, err)
}
