package engine_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/internal/assert/wait"
	"github.com/argyll-systems/argyll/engine/internal/engine"
	"github.com/argyll-systems/argyll/engine/pkg/api"
)

func TestNoDeps(t *testing.T) {
	e := &engine.Engine{}
	fl := api.FlowState{
		Plan: &api.ExecutionPlan{
			Attributes: api.AttributeGraph{},
		},
	}

	assert.False(t, e.HasInputProvider("missing", &fl))
}

func TestNoProviders(t *testing.T) {
	e := &engine.Engine{}
	fl := api.FlowState{
		Plan: &api.ExecutionPlan{
			Attributes: api.AttributeGraph{
				"input": {Providers: []api.StepID{}},
			},
		},
	}

	assert.True(t, e.HasInputProvider("input", &fl))
}

func TestCompletableProvider(t *testing.T) {
	e := &engine.Engine{}
	fl := api.FlowState{
		Plan: &api.ExecutionPlan{
			Attributes: api.AttributeGraph{
				"input": {Providers: []api.StepID{"provider"}},
			},
			Steps: api.Steps{
				"provider": {
					ID:   "provider",
					Name: "Provider",
					Type: api.StepTypeService,
					Attributes: api.AttributeSpecs{
						"input": {Role: api.RoleOutput},
					},
				},
			},
		},
		Executions: api.Executions{
			"provider": {Status: api.StepCompleted},
		},
	}

	assert.False(t, e.HasInputProvider("input", &fl))
	ex := fl.Executions["provider"]
	ex.Outputs = api.Args{"input": "value"}
	fl.Executions["provider"] = ex
	assert.True(t, e.HasInputProvider("input", &fl))
}

func TestFailedProvider(t *testing.T) {
	e := &engine.Engine{}
	fl := api.FlowState{
		Plan: &api.ExecutionPlan{
			Attributes: api.AttributeGraph{
				"input": {Providers: []api.StepID{"provider"}},
			},
			Steps: api.Steps{
				"provider": {
					ID:   "provider",
					Name: "Provider",
					Type: api.StepTypeService,
					Attributes: api.AttributeSpecs{
						"input": {Role: api.RoleOutput},
					},
				},
			},
		},
		Executions: api.Executions{
			"provider": {Status: api.StepFailed},
		},
	}

	assert.False(t, e.HasInputProvider("input", &fl))
}

func TestGoalBlocked(t *testing.T) {
	e := &engine.Engine{}

	fl := api.FlowState{
		Plan: &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{"goal"}},
			Steps: api.Steps{
				"goal": {
					ID:   "goal",
					Name: "Goal",
					Type: api.StepTypeService,
					Attributes: api.AttributeSpecs{
						"required": {
							Role: api.RoleRequired,
						},
					},
				},
				"provider": {
					ID:   "provider",
					Name: "Provider",
					Type: api.StepTypeService,
					Attributes: api.AttributeSpecs{
						"required": {
							Role: api.RoleOutput,
						},
					},
				},
			},
			Attributes: api.AttributeGraph{
				"required": {Providers: []api.StepID{"provider"}},
			},
		},
		Executions: api.Executions{
			"goal": {Status: api.StepPending},
			// provider failed, so required input cannot be satisfied
			"provider": {Status: api.StepFailed},
		},
	}

	assert.True(t, e.IsFlowFailed(&fl))
}

func TestGoalCompleted(t *testing.T) {
	e := &engine.Engine{}

	fl := api.FlowState{
		Plan: &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{"goal"}},
			Steps: api.Steps{
				"goal": {
					ID:   "goal",
					Name: "Goal",
					Type: api.StepTypeService,
				},
			},
		},
		Executions: api.Executions{
			"goal": {Status: api.StepCompleted},
		},
	}

	assert.False(t, e.IsFlowFailed(&fl))
}

func TestIsFlowFailed(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		stepA := helpers.NewStepWithOutputs("step-a", "value")

		stepB := helpers.NewSimpleStep("step-b")
		stepB.Attributes["value"] = &api.AttributeSpec{
			Role: api.RoleRequired,
		}

		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{"step-b"}},
			Steps: api.Steps{
				stepA.ID: stepA,
				stepB.ID: stepB,
			},
		}
		pl.Attributes = api.AttributeGraph{}.AddStep(stepA).AddStep(stepB)

		err := env.Engine.RegisterStep(stepA)
		assert.NoError(t, err)
		err = env.Engine.RegisterStep(stepB)
		assert.NoError(t, err)
		env.MockClient.SetError(stepA.ID, errors.New("step failed"))

		env.WaitFor(wait.StepTerminal(api.FlowStep{
			FlowID: "wf-failed-test",
			StepID: stepA.ID,
		}), func() {
			err = env.Engine.StartPlan("wf-failed-test", pl)
			assert.NoError(t, err)
		})

		fl, err := env.Engine.GetFlowState("wf-failed-test")
		assert.NoError(t, err)
		assert.True(t, env.Engine.IsFlowFailed(&fl))
	})
}

func TestIsFlowNotFailed(t *testing.T) {
	helpers.WithEngine(t, func(eng *engine.Engine) {
		st := helpers.NewSimpleStep("step-ok")

		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{"step-ok"}},
			Steps: api.Steps{st.ID: st},
		}

		err := eng.RegisterStep(st)
		assert.NoError(t, err)

		err = eng.StartPlan("wf-ok-test", pl)
		assert.NoError(t, err)

		fl, err := eng.GetFlowState("wf-ok-test")
		assert.NoError(t, err)
		assert.False(t, eng.IsFlowFailed(&fl))
	})
}

func TestHasInputProvider(t *testing.T) {
	helpers.WithEngine(t, func(eng *engine.Engine) {
		stepA := helpers.NewStepWithOutputs("step-a", "value")

		stepB := helpers.NewSimpleStep("step-b")
		stepB.Attributes["value"] = &api.AttributeSpec{
			Role: api.RoleRequired,
		}

		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{"step-b"}},
			Steps: api.Steps{
				stepA.ID: stepA,
				stepB.ID: stepB,
			},
			Attributes: api.AttributeGraph{
				"value": {
					Providers: []api.StepID{stepA.ID},
					Consumers: []api.StepID{stepB.ID},
				},
			},
		}

		err := eng.RegisterStep(stepA)
		assert.NoError(t, err)
		err = eng.RegisterStep(stepB)
		assert.NoError(t, err)

		err = eng.StartPlan("wf-provider-test", pl)
		assert.NoError(t, err)

		fl, err := eng.GetFlowState("wf-provider-test")
		assert.NoError(t, err)
		assert.True(t, eng.HasInputProvider("value", &fl))
	})
}

func TestHasInputProviderNone(t *testing.T) {
	helpers.WithEngine(t, func(eng *engine.Engine) {
		st := helpers.NewSimpleStep("step-alone")
		st.Attributes["missing"] = &api.AttributeSpec{
			Role: api.RoleRequired,
		}

		pl := &api.ExecutionPlan{
			Goals:      api.Goals{Steps: []api.StepID{"step-alone"}},
			Steps:      api.Steps{st.ID: st},
			Attributes: api.AttributeGraph{},
		}

		err := eng.RegisterStep(st)
		assert.NoError(t, err)

		err = eng.StartPlan("wf-no-provider-test", pl)
		assert.NoError(t, err)

		fl, err := eng.GetFlowState("wf-no-provider-test")
		assert.NoError(t, err)
		assert.False(t, eng.HasInputProvider("missing", &fl))
	})
}

func TestGetStateNotFound(t *testing.T) {
	helpers.WithEngine(t, func(eng *engine.Engine) {
		_, err := eng.GetFlowState("nonexistent")
		assert.ErrorIs(t, err, api.ErrFlowNotFound)
	})
}

func TestGetFlowState(t *testing.T) {
	helpers.WithStartedEngine(t, func(eng *engine.Engine) {
		st := helpers.NewSimpleStep("state-step")

		err := eng.RegisterStep(st)
		assert.NoError(t, err)

		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{"state-step"}},
			Steps: api.Steps{st.ID: st},
		}

		err = eng.StartPlan("wf-state", pl)
		assert.NoError(t, err)

		fl, err := eng.GetFlowState("wf-state")
		assert.NoError(t, err)
		assert.Equal(t, api.FlowID("wf-state"), fl.ID)
		assert.NotNil(t, fl.Status)
	})
}

func TestGetStatusActive(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		err := env.SeedFlow("wf-active", api.FlowActive, nil)
		assert.NoError(t, err)

		status, err := env.Engine.GetFlowStatus("wf-active")
		assert.NoError(t, err)
		assert.Equal(t, api.FlowActive, status)
	})
}

func TestGetStatusCompleted(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		err := env.SeedFlow("wf-completed", api.FlowCompleted, nil)
		assert.NoError(t, err)

		status, err := env.Engine.GetFlowStatus("wf-completed")
		assert.NoError(t, err)
		assert.Equal(t, api.FlowCompleted, status)
	})
}

func TestGetStatusFailed(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		err := env.SeedFlow("wf-failed", api.FlowFailed, nil)
		assert.NoError(t, err)

		status, err := env.Engine.GetFlowStatus("wf-failed")
		assert.NoError(t, err)
		assert.Equal(t, api.FlowFailed, status)
	})
}

func TestGetStatusChild(t *testing.T) {
	for _, status := range []api.FlowStatus{
		api.FlowActive, api.FlowCompleted, api.FlowFailed,
	} {
		t.Run(string(status), func(t *testing.T) {
			helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
				fid := api.FlowID("parent:sub:" + string(status))
				assert.NoError(t, env.SeedFlow(fid, status, nil))

				res, err := env.Engine.GetFlowStatus(fid)
				assert.NoError(t, err)
				assert.Equal(t, status, res)
			})
		})
	}
}

func TestGetStatusNotFound(t *testing.T) {
	helpers.WithEngine(t, func(eng *engine.Engine) {
		_, err := eng.GetFlowStatus("nonexistent")
		assert.ErrorIs(t, err, api.ErrFlowNotFound)
	})
}

func TestGetStatusInvalid(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		err := env.RaiseFlowEvents("wf-invalid", helpers.FlowEvent{
			Type: api.EventTypeFlowDeactivated,
			Data: api.FlowDeactivatedEvent{
				FlowID: "wf-invalid",
				Status: "bogus",
			},
		})
		assert.NoError(t, err)

		_, err = env.Engine.GetFlowStatus("wf-invalid")
		assert.ErrorIs(t, err, engine.ErrInvalidFlowStatus)
	})
}

func TestGetAttributes(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		// Create a step that produces multiple output attributes
		st := helpers.NewStepWithOutputs("step-attrs", "key1", "key2")

		err := env.Engine.RegisterStep(st)
		assert.NoError(t, err)

		// Configure mock to return multiple output values
		env.MockClient.SetResponse("step-attrs", api.Args{
			"key1": "value1",
			"key2": float64(42),
		})

		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{"step-attrs"}},
			Steps: api.Steps{st.ID: st},
		}

		fl := env.WaitForFlowStatus("wf-getattrs", func() {
			err = env.Engine.StartPlan("wf-getattrs", pl)
			assert.NoError(t, err)
		})

		attrs := fl.GetAttributes()
		assert.Len(t, attrs, 2)
		assert.Equal(t, "value1", attrs["key1"])
		assert.Equal(t, float64(42), attrs["key2"])
	})
}

func TestGetAttribute(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		st := helpers.NewSimpleStep("attr-step")
		st.Attributes = api.AttributeSpecs{
			"result": {Role: api.RoleOutput},
		}
		assert.NoError(t, env.Engine.RegisterStep(st))
		env.MockClient.SetResponse(st.ID, api.Args{"result": "ok"})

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

		fl := env.WaitForFlowStatus("wf-attr", func() {
			err := env.Engine.StartPlan("wf-attr", pl)
			assert.NoError(t, err)
		})
		assert.Equal(t, api.FlowCompleted, fl.Status)

		value, ok, err := env.Engine.GetAttribute("wf-attr", "result")
		assert.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, "ok", value)

		_, ok, err = env.Engine.GetAttribute("wf-attr", "missing")
		assert.NoError(t, err)
		assert.False(t, ok)
	})
}
