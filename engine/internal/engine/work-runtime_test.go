package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/flow"
)

func TestInlineScriptChain(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		double := &api.Step{
			ID:   "double",
			Name: "Double",
			Type: api.StepTypeScript,
			Script: &api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return { y = x * 2 }",
			},
			Attributes: api.AttributeSpecs{
				"x": {Role: api.RoleRequired},
				"y": {Role: api.RoleOutput},
			},
		}
		bad := &api.Step{
			ID:   "bad",
			Name: "Bad",
			Type: api.StepTypeScript,
			Script: &api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "error('boom')",
			},
			Attributes: api.AttributeSpecs{
				"y": {Role: api.RoleRequired},
				"z": {Role: api.RoleOutput},
			},
		}
		assert.NoError(t, env.Engine.RegisterStep(double))
		assert.NoError(t, env.Engine.RegisterStep(bad))

		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{bad.ID}},
			Steps: api.Steps{
				double.ID: double,
				bad.ID:    bad,
			},
			Attributes: api.AttributeGraph{
				"x": {Consumers: []api.StepID{double.ID}},
				"y": {
					Providers: []api.StepID{double.ID},
					Consumers: []api.StepID{bad.ID},
				},
				"z": {Providers: []api.StepID{bad.ID}},
			},
			Required: []api.Name{"x"},
		}
		assert.NoError(t, env.Engine.StartPlan("wf-inline", pl,
			flow.WithInit(api.InitArgs{"x": {float64(2)}}),
		))

		fl, err := env.Engine.GetFlowState("wf-inline")
		assert.NoError(t, err)
		assert.Equal(t, api.FlowFailed, fl.Status)
		assert.Equal(t, api.StepCompleted, fl.Executions[double.ID].Status)
		assert.EqualValues(t, 4, fl.Executions[double.ID].Outputs["y"])
		assert.Equal(t, api.StepFailed, fl.Executions[bad.ID].Status)
	})
}
