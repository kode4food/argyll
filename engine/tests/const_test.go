package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/flow"
)

// TestConstAttribute verifies const attributes always use their default value
func TestConstAttribute(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		st := helpers.NewScriptStep(
			"step-const", api.ScriptLangLua, `return {result = const_value}`, "result",
		)
		st.Attributes["const_value"] = &api.AttributeSpec{
			Role:  api.RoleConst,
			Const: &api.ConstConfig{Value: `"fixed"`},
		}

		assert.NoError(t, env.Engine.RegisterStep(st))

		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{st.ID}},
			Steps: api.Steps{st.ID: st},
			Attributes: api.AttributeGraph{
				"result": {
					Providers: []api.StepID{st.ID},
					Consumers: []api.StepID{},
				},
			},
		}

		id := api.FlowID("test-const-attribute")
		fl := env.WaitForFlowStatus(id, func() {
			err := env.Engine.StartPlan(id, pl,
				flow.WithInit(api.InitArgs{"const_value": {"override"}}),
			)
			assert.NoError(t, err)
		})
		assert.Equal(t, api.FlowCompleted, fl.Status)
		assert.Equal(t, "fixed", fl.Attributes["result"][0].Value)
	})
}
