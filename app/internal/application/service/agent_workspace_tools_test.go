package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"gaze/internal/types"
)

type countingTool struct{ calls int }

func (t *countingTool) Name() string                { return types.AgentToolWebSearch }
func (t *countingTool) Description() string         { return "stub" }
func (t *countingTool) Parameters() json.RawMessage { return json.RawMessage(`{}`) }
func (t *countingTool) Execute(context.Context, json.RawMessage) (*types.ToolResult, error) {
	t.calls++
	return &types.ToolResult{Success: true, Output: "ok"}, nil
}

func TestCappedWebSearchToolEnforcesPerTurnLimit(t *testing.T) {
	inner := &countingTool{}
	tool := &cappedWebSearchTool{inner: inner, remaining: agentWorkspaceWebSearchMaxCalls}
	for i := 0; i < agentWorkspaceWebSearchMaxCalls; i++ {
		result, err := tool.Execute(context.Background(), nil)
		assert.NoError(t, err)
		assert.True(t, result.Success)
	}
	blocked, err := tool.Execute(context.Background(), nil)
	assert.NoError(t, err)
	assert.False(t, blocked.Success)
	assert.Contains(t, blocked.Error, "上限")
	assert.Equal(t, agentWorkspaceWebSearchMaxCalls, inner.calls)
}
