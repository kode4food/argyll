package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/internal/engine"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/util"
)

func TestSpaceSubFlowReferences(t *testing.T) {
	helpers.WithEngine(t, func(eng *engine.Engine) {
		goal := helpers.NewSimpleStep("goal")
		goal.Tags = api.Tags{"domain:payments"}
		assert.NoError(t, eng.RegisterStep(goal))

		subFlow := &api.Step{
			ID:         "sub-flow",
			Name:       "Sub-flow",
			Type:       api.StepTypeFlow,
			Attributes: api.AttributeSpecs{},
			Flow: &api.FlowConfig{
				Goals:   api.Goals{Steps: []api.StepID{goal.ID}},
				SpaceID: "payments",
			},
		}
		err := eng.RegisterStep(subFlow)
		assert.ErrorIs(t, err, api.ErrSpaceNotFound)

		sp := api.Space{
			ID:   "payments",
			Name: "Payments",
			QBE:  api.SpaceQuery{{"domain:payments"}},
		}
		assert.NoError(t, eng.RegisterSpace(sp))
		assert.NoError(t, eng.RegisterStep(subFlow))

		changedGoal := goal.Copy()
		changedGoal.Tags = api.Tags{"domain:inventory"}
		err = eng.UpdateStep(changedGoal)
		assert.ErrorIs(t, err, engine.ErrSpaceGoalExcluded)

		changedSpace := sp
		changedSpace.QBE = api.SpaceQuery{{"domain:inventory"}}
		err = eng.UpdateSpace(changedSpace)
		assert.ErrorIs(t, err, engine.ErrSpaceGoalExcluded)

		err = eng.UnregisterStep(goal.ID)
		assert.ErrorIs(t, err, engine.ErrSubFlowGoalInUse)
		err = eng.UnregisterSpace(sp.ID)
		assert.ErrorIs(t, err, engine.ErrSpaceInUse)

		updated := subFlow.Copy()
		updated.Flow = util.MutableCopy(updated.Flow)
		updated.Flow.SpaceID = ""
		assert.NoError(t, eng.UpdateStep(updated))
		assert.NoError(t, eng.UnregisterStep(goal.ID))
		assert.NoError(t, eng.UnregisterSpace(sp.ID))
	})
}

func TestSpaceFeedReferences(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		withProvider(t, env)
		assert.NoError(t, env.Engine.RegisterSpace(billingSpace()))
		f := newTestFeed()
		f.SpaceID = "billing"
		assert.NoError(t, env.Engine.RegisterFeed(f))

		err := env.Engine.UnregisterSpace("billing")
		assert.ErrorIs(t, err, engine.ErrSpaceInUse)

		assert.NoError(t, env.Engine.UnregisterFeed(f.ID))
		assert.NoError(t, env.Engine.UnregisterSpace("billing"))
	})
}
