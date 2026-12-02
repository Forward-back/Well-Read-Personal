package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gaze/internal/types"
)

func TestParsePlanSteps(t *testing.T) {
	steps := parsePlanSteps("# 计划\n\n- [ ] 第一步\n- [x] 第二步\n* [ ] 第三步\n")
	require.Len(t, steps, 3)
	require.Equal(t, "第一步", steps[0].Title)
	require.Equal(t, types.AgentPlanStepPending, steps[0].Status)
	require.Equal(t, types.AgentPlanStepDone, steps[1].Status)
	require.Equal(t, "第三步", steps[2].Title)
}

func TestSetPlanStepStatus(t *testing.T) {
	markdown := "- [ ] A\n- [ ] B\n"
	updated, err := setPlanStepStatus(markdown, 1, types.AgentPlanStepDone)
	require.NoError(t, err)
	require.Equal(t, "- [ ] A\n- [x] B\n", updated)
	_, err = setPlanStepStatus(markdown, 5, types.AgentPlanStepDone)
	require.Error(t, err)
}
