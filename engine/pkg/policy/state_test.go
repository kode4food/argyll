package policy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/policy"
)

func TestStepStatusPolicy(t *testing.T) {
	assert.True(t, policy.StepPending(api.StepPending))
	assert.True(t, policy.StepActive(api.StepActive))
	assert.True(t, policy.StepFailed(api.StepFailed))

	assert.True(t, policy.StepComplete(api.StepCompleted))
	assert.True(t, policy.StepComplete(api.StepSkipped))
	assert.False(t, policy.StepComplete(api.StepFailed))

	assert.True(t, policy.StepSucceeded(api.StepCompleted))
	assert.False(t, policy.StepSucceeded(api.StepSkipped))
	assert.True(t, policy.StepTerminal(api.StepCompleted))
	assert.True(t, policy.StepTerminal(api.StepFailed))
}

func TestWorkStatusPolicy(t *testing.T) {
	assert.True(t, policy.WorkActive(api.WorkActive))
	assert.False(t, policy.WorkActive(api.WorkPending))

	assert.True(t, policy.WorkBlocksFlowDeactivation(api.WorkPending))
	assert.True(t, policy.WorkBlocksFlowDeactivation(api.WorkActive))
	assert.True(t, policy.WorkBlocksFlowDeactivation(api.WorkCompPending))
	assert.True(t, policy.WorkBlocksFlowDeactivation(api.WorkCompensating))
	assert.False(t, policy.WorkBlocksFlowDeactivation(api.WorkSucceeded))
	assert.False(t, policy.WorkBlocksFlowDeactivation(api.WorkCompensated))
	assert.False(t, policy.WorkBlocksFlowDeactivation(api.WorkCompFailed))

	assert.True(t, policy.WorkSucceeded(api.WorkSucceeded))
	assert.False(t, policy.WorkSucceeded(api.WorkFailed))

	assert.True(t, policy.WorkPending(api.WorkPending))
	assert.False(t, policy.WorkPending(api.WorkActive))

	assert.True(t, policy.WorkNotCompleted(api.WorkNotCompleted))
	assert.False(t, policy.WorkNotCompleted(api.WorkSucceeded))

	assert.True(t, policy.WorkClaimableForRetry(api.WorkPending))
	assert.True(t, policy.WorkClaimableForRetry(api.WorkNotCompleted))
	assert.False(t, policy.WorkClaimableForRetry(api.WorkFailed))
	assert.False(t, policy.WorkClaimableForRetry(api.WorkActive))

	assert.True(t, policy.WorkCompPending(api.WorkCompPending))
	assert.False(t, policy.WorkCompPending(api.WorkCompensating))
	assert.True(t, policy.WorkCompActive(api.WorkCompensating))
	assert.False(t, policy.WorkCompActive(api.WorkCompPending))
	assert.True(t, policy.WorkCompUnsettled(api.WorkCompPending))
	assert.True(t, policy.WorkCompUnsettled(api.WorkCompensating))
	assert.False(t, policy.WorkCompUnsettled(api.WorkCompensated))

	assert.True(t, policy.WorkEffectStands(api.WorkSucceeded))
	assert.True(t, policy.WorkEffectStands(api.WorkCompFailed))
	assert.False(t, policy.WorkEffectStands(api.WorkCompensated))
	assert.False(t, policy.WorkEffectStands(api.WorkFailed))
}

func TestTransitionPolicy(t *testing.T) {
	assert.True(t, policy.FlowTerminal(api.FlowCompleted))
	assert.False(t, policy.FlowTerminal(api.FlowActive))

	can := func(from, to api.WorkStatus) bool {
		return policy.WorkCanTransition(
			policy.TransitionArgs[api.WorkStatus]{
				From: from,
				To:   to,
			},
		)
	}
	assert.True(t, can(api.WorkPending, api.WorkActive))
	assert.False(t, can(api.WorkActive, api.WorkActive))
	assert.False(t, can(api.WorkCompensating, api.WorkCompensating))
	assert.True(t, can(api.WorkCompensating, api.WorkCompPending))
	assert.True(t, can(api.WorkCompPending, api.WorkCompensating))
	assert.False(t, can(api.WorkSucceeded, api.WorkActive))
}

func TestTransitionsRejectSameState(t *testing.T) {
	for status := range policy.FlowTransitions {
		assert.False(t, policy.FlowTransitions.CanTransition(
			policy.TransitionArgs[api.FlowStatus]{
				From: status,
				To:   status,
			},
		))
	}
	for status := range policy.StepTransitions {
		assert.False(t, policy.StepTransitions.CanTransition(
			policy.TransitionArgs[api.StepStatus]{
				From: status,
				To:   status,
			},
		))
	}
	for status := range policy.WorkTransitions {
		assert.False(t, policy.WorkTransitions.CanTransition(
			policy.TransitionArgs[api.WorkStatus]{
				From: status,
				To:   status,
			},
		))
	}
}
