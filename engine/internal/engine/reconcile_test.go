package engine_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/timebox"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/internal/assert/wait"
	"github.com/argyll-systems/argyll/engine/internal/engine"
	"github.com/argyll-systems/argyll/engine/internal/engine/scheduler"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
	"github.com/argyll-systems/argyll/engine/pkg/util"
)

var (
	errTransient = fmt.Errorf("%w: transient failure", api.ErrWorkNotCompleted)
)

func TestRecoverEmptyStep(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		st := helpers.NewStepWithOutputs("empty", "result")
		fid := api.FlowID("recover-empty")
		err := env.RaiseFlowEvents(
			fid,
			helpers.FlowEvent{
				Type: api.EventTypeFlowStarted,
				Data: api.FlowStartedEvent{
					FlowID: fid,
					Plan: &api.ExecutionPlan{
						Goals: api.Goals{Steps: []api.StepID{st.ID}},
						Steps: api.Steps{st.ID: st},
					},
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeStepStarted,
				Data: api.StepStartedEvent{
					FlowID: fid,
					StepID: st.ID,
				},
			},
		)
		assert.NoError(t, err)
		assert.NoError(t, env.Engine.RecoverFlow(fid))
		fl, err := env.Engine.GetFlowState(fid)
		assert.NoError(t, err)
		assert.Equal(t, api.FlowCompleted, fl.Status)
		assert.False(t, fl.DeactivatedAt.IsZero())
		assert.Empty(t, env.MockClient.GetInvocations())
	})
}

func TestRecoverSatisfiedGoal(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		st := helpers.NewStepWithOutputs("satisfied", "result")
		assert.NoError(t, env.Engine.RegisterStep(st))
		req := api.ExecutionPlanRequest{
			Goals: api.Goals{Steps: []api.StepID{st.ID}},
			Init:  api.InitArgs{"result": {"ready"}},
		}
		pl, err := env.Engine.CreatePlan(req)
		assert.NoError(t, err)
		fid := api.FlowID("recover-satisfied")
		err = env.RaiseFlowEvents(
			fid, helpers.FlowEvent{
				Type: api.EventTypeFlowStarted,
				Data: api.FlowStartedEvent{
					FlowID: fid,
					Plan:   pl,
					Init:   req.Init,
				},
			},
		)
		assert.NoError(t, err)
		assert.NoError(t, env.Engine.RecoverFlow(fid))
		fl, err := env.Engine.GetFlowState(fid)
		assert.NoError(t, err)
		assert.Equal(t, api.FlowCompleted, fl.Status)
		assert.False(t, fl.DeactivatedAt.IsZero())
		assert.Empty(t, env.MockClient.GetInvocations())
	})
}

func TestRecoverBrokenMatch(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		st := helpers.NewStepWithOutputs("broken-match", "result")
		st.Attributes["value"] = &api.AttributeSpec{
			Role: api.RoleRequired,
			Required: &api.RequiredConfig{Match: &api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return value.nonexistent.field == 1",
			}},
		}
		fid := api.FlowID("recover-match")
		assert.NoError(t, env.RaiseFlowEvents(fid, helpers.FlowEvent{
			Type: api.EventTypeFlowStarted,
			Data: api.FlowStartedEvent{
				FlowID: fid,
				Plan: &api.ExecutionPlan{
					Goals: api.Goals{Steps: []api.StepID{st.ID}},
					Steps: api.Steps{st.ID: st},
				},
				Init: api.InitArgs{"value": {map[string]any{}}},
			},
		}))
		assert.NoError(t, env.Engine.RecoverFlow(fid))
		fl, err := env.Engine.GetFlowState(fid)
		assert.NoError(t, err)
		assert.Equal(t, api.FlowFailed, fl.Status)
		assert.Equal(t, api.StepFailed, fl.Executions[st.ID].Status)
		assert.False(t, fl.DeactivatedAt.IsZero())
		assert.Empty(t, env.MockClient.GetInvocations())
	})
}

func TestRecoverMissingAll(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		first := helpers.NewStepWithOutputs("first", "data")
		second := helpers.NewStepWithOutputs("second", "data")
		st := helpers.NewStepWithOutputs("consumer", "result")
		st.Attributes["data"] = &api.AttributeSpec{
			Role:     api.RoleRequired,
			Required: &api.RequiredConfig{Collect: api.InputCollectAll},
		}
		fid := api.FlowID("recover-all")
		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{st.ID}},
			Steps: api.Steps{
				first.ID:  first,
				second.ID: second,
				st.ID:     st,
			},
			Attributes: api.AttributeGraph{
				"data": {
					Providers: []api.StepID{first.ID, second.ID},
					Consumers: []api.StepID{st.ID},
				},
			},
		}
		assert.NoError(t, env.RaiseFlowEvents(fid,
			helpers.FlowEvent{
				Type: api.EventTypeFlowStarted,
				Data: api.FlowStartedEvent{
					FlowID: fid,
					Plan:   pl,
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeStepStarted,
				Data: api.StepStartedEvent{
					FlowID: fid,
					StepID: first.ID,
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeAttributeSet,
				Data: api.AttributeSetEvent{
					FlowID: fid,
					StepID: first.ID,
					Key:    "data",
					Value:  "x",
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeStepCompleted,
				Data: api.StepCompletedEvent{
					FlowID:  fid,
					StepID:  first.ID,
					Outputs: api.Args{"data": "x"},
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeStepStarted,
				Data: api.StepStartedEvent{
					FlowID: fid,
					StepID: second.ID,
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeStepCompleted,
				Data: api.StepCompletedEvent{
					FlowID: fid,
					StepID: second.ID,
				},
			},
		))
		assert.NoError(t, env.Engine.RecoverFlow(fid))
		fl, err := env.Engine.GetFlowState(fid)
		assert.NoError(t, err)
		assert.Equal(t, api.FlowFailed, fl.Status)
		assert.Equal(t, api.StepFailed, fl.Executions[st.ID].Status)
		assert.False(t, fl.DeactivatedAt.IsZero())
		assert.Empty(t, env.MockClient.GetInvocations())
	})
}

func TestRecoverAbandonedWork(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		st := helpers.NewStepWithOutputs("failed", "result")
		fid := api.FlowID("recover-abandoned")
		assert.NoError(t, env.RaiseFlowEvents(fid,
			helpers.FlowEvent{
				Type: api.EventTypeFlowStarted,
				Data: api.FlowStartedEvent{
					FlowID: fid,
					Plan: &api.ExecutionPlan{
						Goals: api.Goals{Steps: []api.StepID{st.ID}},
						Steps: api.Steps{st.ID: st},
					},
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeStepStarted,
				Data: api.StepStartedEvent{
					FlowID:    fid,
					StepID:    st.ID,
					WorkItems: map[api.Token]api.Args{"pending": {}},
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeStepFailed,
				Data: api.StepFailedEvent{
					FlowID: fid,
					StepID: st.ID,
					Error:  "failed",
				},
			},
			helpers.FlowEvent{
				Type: api.EventTypeFlowFailed,
				Data: api.FlowFailedEvent{
					FlowID: fid,
					Error:  "failed",
				},
			},
		))
		assert.NoError(t, env.Engine.RecoverFlow(fid))
		fl, err := env.Engine.GetFlowState(fid)
		assert.NoError(t, err)
		assert.Equal(t, api.WorkFailed, fl.Executions[st.ID].WorkItems["pending"].Status)
		assert.False(t, fl.DeactivatedAt.IsZero())
		status, err := env.Engine.GetFlowStatus(fid)
		assert.NoError(t, err)
		assert.Equal(t, api.FlowFailed, status)
		before, err := env.Engine.GetFlowEvents(fid)
		assert.NoError(t, err)
		assert.NoError(t, env.Engine.RecoverFlow(fid))
		after, err := env.Engine.GetFlowEvents(fid)
		assert.NoError(t, err)
		assert.Len(t, after, len(before))
	})
}

// TestCommittedEventFilter proves only deferred dispatch requests reconciling
func TestCommittedEventFilter(t *testing.T) {
	types := map[api.EventType]bool{
		api.EventTypeAttributeSet:       false,
		api.EventTypeWorkRetryScheduled: false,
		api.EventTypeDispatchDeferred:   true,
		"future_flow_event":             false,
	}
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		st := helpers.NewSimpleStep("reconcile-filter-step")
		assert.NoError(t, env.Engine.RegisterStep(st))

		for typ, schedules := range types {
			t.Run(string(typ), func(t *testing.T) {
				fid := api.FlowID("wf-filter-" + typ)
				fs := api.FlowStep{
					FlowID: fid,
					StepID: st.ID,
				}
				seedRetryScheduledFlow(env, fs, "work-a")
				before := scheduleKeys(t, env)

				env.Engine.HandleCommitted(&timebox.Event{
					AggregateID: events.FlowKey(fid),
					Type:        timebox.EventType(typ),
				})
				after := scheduleKeys(t, env)
				if schedules {
					assert.NotEqual(t, before, after)
					return
				}
				assert.Equal(t, before, after)
			})
		}
	})
}

// TestDuplicateRecoveryStartsWorkOnce proves the deterministic task keys collapse a recovery that
// runs more than once
func TestDuplicateRecoveryStartsWorkOnce(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		st := helpers.NewSimpleStep("reconcile-dup-step")
		assert.NoError(t, env.Engine.RegisterStep(st))

		invocations := make(chan api.StepID, 4)
		env.MockClient.SetInvoke(st.ID,
			func(*api.Step, api.Args, api.Metadata) (api.Args, error) {
				invocations <- st.ID
				return api.Args{}, nil
			},
		)

		id := api.FlowID("wf-reconcile-dup")
		fs := api.FlowStep{
			FlowID: id,
			StepID: st.ID,
		}
		tkn := api.Token("work-a")

		env.WaitFor(wait.WorkStarted(fs), func() {
			seedRetryScheduledFlow(env, fs, tkn)
			assert.NoError(t, env.Engine.RecoverFlow(id))
			assert.NoError(t, env.Engine.RecoverFlow(id))
		})

		assert.Equal(t, st.ID, <-invocations)
		select {
		case <-invocations:
			t.Fatal("work was started more than once")
		case <-time.After(300 * time.Millisecond):
		}
	})
}

// TestBatchUsesFinalState proves recovery reads the projection at the end of the committed batch.
// The intermediate state carries a lapsed retry, so a per-event reading would dispatch work the
// final state has already settled
func TestBatchUsesFinalState(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		st := helpers.NewSimpleStep("reconcile-batch-step")
		assert.NoError(t, env.Engine.RegisterStep(st))

		invocations := make(chan api.StepID, 4)
		env.MockClient.SetInvoke(st.ID,
			func(*api.Step, api.Args, api.Metadata) (api.Args, error) {
				invocations <- st.ID
				return api.Args{}, nil
			},
		)

		id := api.FlowID("wf-reconcile-batch")
		fs := api.FlowStep{
			FlowID: id,
			StepID: st.ID,
		}
		tkn := api.Token("work-a")

		seedRetryScheduledFlow(env, fs, tkn, helpers.FlowEvent{
			Type: api.EventTypeWorkSucceeded,
			Data: api.WorkSucceededEvent{
				FlowID:  id,
				StepID:  st.ID,
				Token:   tkn,
				Outputs: api.Args{},
			},
		})
		assert.NoError(t, env.Engine.RecoverFlow(id))

		select {
		case <-invocations:
			t.Fatal("settled work was dispatched from an intermediate state")
		case <-time.After(300 * time.Millisecond):
		}

		fl, err := env.Engine.GetFlowState(id)
		assert.NoError(t, err)
		assert.Equal(t, api.WorkSucceeded, fl.Executions[st.ID].WorkItems[tkn].Status)
	})
}

// TestConcurrentReplicasStartWorkOnce proves optimistic concurrency lets only one replica commit
// the claim when both reconcile the same condition
func TestConcurrentReplicasStartWorkOnce(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		cfg := util.MutableCopy(env.Config)
		cfg.NodeID = "node-concurrent"

		peer, unsub, err := env.NewEngineWithConfig(cfg, env.Dependencies())
		assert.NoError(t, err)
		defer func() {
			unsub()
			assert.NoError(t, peer.Stop())
		}()

		st := helpers.NewSimpleStep("reconcile-concurrent-step")
		assert.NoError(t, env.Engine.RegisterStep(st))
		env.MockClient.SetResponse(st.ID, api.Args{})

		assert.NoError(t, env.Engine.Start())
		assert.NoError(t, peer.Start())

		id := api.FlowID("wf-reconcile-concurrent")
		fs := api.FlowStep{
			FlowID: id,
			StepID: st.ID,
		}
		tkn := api.Token("work-a")

		seedRetryScheduledFlow(env, fs, tkn)

		// Both replicas race the same still-projected condition
		var wg sync.WaitGroup
		for _, eng := range []*engine.Engine{env.Engine, peer} {
			wg.Go(func() {
				assert.NoError(t, eng.RecoverFlow(id))
			})
		}
		wg.Wait()

		fl := helpers.WaitForFlowState(t, env.Engine, helpers.FlowStateQuery{
			FlowID:  id,
			Timeout: wait.DefaultTimeout,
			Accept: func(fl api.FlowState) bool {
				return fl.Executions[st.ID].WorkItems[tkn].Status ==
					api.WorkSucceeded
			},
		})
		assert.Equal(t, api.WorkSucceeded, fl.Executions[st.ID].WorkItems[tkn].Status)
		assert.Len(t, env.MockClient.GetInvocations(), 1)
	})
}

// TestTransientFailureRearms proves a failing attempt keeps being retried while its projected retry
// condition stands
func TestTransientFailureRearms(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.Start())

		st := helpers.NewSimpleStep("reconcile-transient-step")
		st.WorkConfig = &api.WorkConfig{
			MaxRetries:  3,
			InitBackoff: 1,
			MaxBackoff:  1,
			BackoffType: api.BackoffTypeFixed,
		}
		assert.NoError(t, env.Engine.RegisterStep(st))

		var attempts atomic.Int32
		env.MockClient.SetInvoke(st.ID,
			func(*api.Step, api.Args, api.Metadata) (api.Args, error) {
				if attempts.Add(1) < 3 {
					return nil, errTransient
				}
				return api.Args{}, nil
			},
		)

		id := api.FlowID("wf-reconcile-transient")
		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{st.ID}},
			Steps: api.Steps{st.ID: st},
		}
		assert.NoError(t, env.Engine.StartPlan(id, pl))

		fl := env.WaitForTerminalFlow(id)
		assert.Equal(t, api.FlowCompleted, fl.Status)
		assert.Equal(t, int32(3), attempts.Load())
	})
}

// TestScriptCannotStayActive proves a script whose executor died between the WorkStarted commit and
// the invocation is settled by its recovery deadline
func TestScriptCannotStayActive(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		st := &api.Step{
			ID:   "reconcile-script-step",
			Name: "Script Step",
			Type: api.StepTypeScript,
			Script: &api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return {}",
			},
			Attributes: api.AttributeSpecs{},
		}
		assert.NoError(t, env.Engine.RegisterStep(st))

		// A short step timeout, since that is what bounds a script
		cfg := util.MutableCopy(env.Config)
		cfg.StepTimeout = 200
		cfg.NodeID = "node-script"

		peer, unsub, err := env.NewEngineWithConfig(cfg, env.Dependencies())
		assert.NoError(t, err)
		defer func() {
			unsub()
			assert.NoError(t, peer.Stop())
		}()

		id := api.FlowID("wf-reconcile-script")
		fs := api.FlowStep{
			FlowID: id,
			StepID: st.ID,
		}
		tkn := api.Token("work-a")
		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{st.ID}},
			Steps: api.Steps{st.ID: st},
		}

		// The state a node leaves behind when it dies before invoking
		assert.NoError(t, env.SeedStartedWork(fs, pl, tkn))
		assert.NoError(t, peer.Start())

		fl := helpers.WaitForFlowState(t, peer, helpers.FlowStateQuery{
			FlowID:  id,
			Timeout: wait.DefaultTimeout,
			Accept: func(fl api.FlowState) bool {
				return fl.Status == api.FlowCompleted
			},
		})
		assert.Equal(t, api.WorkSucceeded, fl.Executions[st.ID].WorkItems[tkn].Status)
	})
}

// TestDeferredDispatchResumesWhenHealthy proves work committed while no replica could act is picked
// up on recovery, with no call to RecoverFlow
func TestDeferredDispatchResumesWhenHealthy(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		st := helpers.NewSimpleStep("reconcile-deferred-step")
		assert.NoError(t, env.Engine.RegisterStep(st))
		env.MockClient.SetResponse(st.ID, api.Args{})
		assert.NoError(t, env.Engine.UpdateStepHealth(st.ID, api.HealthUnhealthy, "offline"))
		assert.NoError(t, env.Engine.Start())

		id := api.FlowID("wf-reconcile-deferred")
		pl := &api.ExecutionPlan{
			Goals: api.Goals{Steps: []api.StepID{st.ID}},
			Steps: api.Steps{st.ID: st},
		}
		assert.NoError(t, env.Engine.StartPlan(id, pl))

		assert.False(t, env.MockClient.WaitForInvocation(st.ID, 300*time.Millisecond))

		assert.NoError(t, env.Engine.UpdateStepHealth(st.ID, api.HealthHealthy, ""))
		assert.True(t, env.MockClient.WaitForInvocation(st.ID, wait.DefaultTimeout))
	})
}

func seedRetryScheduledFlow(
	env *helpers.TestEngineEnv, fs api.FlowStep, tkn api.Token, extra ...helpers.FlowEvent,
) {
	pl := &api.ExecutionPlan{
		Goals: api.Goals{Steps: []api.StepID{fs.StepID}},
		Steps: api.Steps{fs.StepID: mustStep(env, fs.StepID)},
	}
	evs := []helpers.FlowEvent{
		{
			Type: api.EventTypeFlowStarted,
			Data: api.FlowStartedEvent{
				FlowID: fs.FlowID,
				Plan:   pl,
				Init:   api.InitArgs{},
			},
		},
		{
			Type: api.EventTypeStepStarted,
			Data: api.StepStartedEvent{
				FlowID:    fs.FlowID,
				StepID:    fs.StepID,
				Inputs:    api.Args{},
				WorkItems: map[api.Token]api.Args{tkn: {}},
			},
		},
		{
			Type: api.EventTypeWorkRetryScheduled,
			Data: api.WorkRetryScheduledEvent{
				FlowID:      fs.FlowID,
				StepID:      fs.StepID,
				Token:       tkn,
				RetryCount:  1,
				NextRetryAt: scheduler.Now().Add(-time.Second),
				Error:       "retry",
			},
		},
	}
	assert.NoError(env.T, env.RaiseFlowEvents(fs.FlowID, append(evs, extra...)...))
}

func mustStep(env *helpers.TestEngineEnv, sid api.StepID) *api.Step {
	cat, err := env.Engine.GetCatalogState()
	assert.NoError(env.T, err)
	return cat.Steps[sid]
}

func scheduleKeys(t *testing.T, env *helpers.TestEngineEnv) util.Set[timebox.ScheduleKey] {
	t.Helper()
	keys, err := env.ScheduleKeys()
	assert.NoError(t, err)
	return keys
}
