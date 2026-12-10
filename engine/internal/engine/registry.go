package engine

import (
	"fmt"

	"github.com/argyll-systems/timebox"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
	"github.com/argyll-systems/argyll/engine/pkg/util/call"
)

type catalogTx struct {
	storeTx
	ag *CatalogAggregator
}

var (
	ErrSubFlowGoalInUse = api.NewProblemError(api.ProblemInUse, "goal in use")
)

// RegisterStep registers a new step with the engine after validating its configuration and checking
// for conflicts
func (e *Engine) RegisterStep(st *api.Step) error {
	return e.catalogTx(func(tx *catalogTx) error {
		return tx.register(st)
	})
}

// RegisterSteps registers several steps in one transaction, so a conflict among them leaves the
// catalog as it was
func (e *Engine) RegisterSteps(steps ...*api.Step) error {
	return e.catalogTx(func(tx *catalogTx) error {
		for _, st := range steps {
			if err := tx.register(st); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateStep updates an existing step registration with new configuration after validation
func (e *Engine) UpdateStep(st *api.Step) error {
	return e.catalogTx(func(tx *catalogTx) error {
		return tx.update(st)
	})
}

// UnregisterStep removes a step from the engine registry
func (e *Engine) UnregisterStep(sid api.StepID) error {
	return e.catalogTx(func(tx *catalogTx) error {
		return tx.remove(sid)
	})
}

func (e *Engine) catalogTx(fn func(*catalogTx) error) error {
	return e.engStore.Transact(func(t *timebox.Transaction) error {
		tx := storeTx{
			Engine:      e,
			Transaction: t,
		}
		_, err := tx.catalogTx(fn)
		return err
	})
}

func (e *Engine) validateStep(st *api.Step) error {
	if err := call.Perform(
		st.Validate, call.WithArg(e.mapper.validateStep, st),
		call.WithArg(e.scripts.ValidateStep, st), call.WithArg(e.steps.Validate, st),
	); err != nil {
		return fmt.Errorf("%w: %w", api.ErrInvalidStep, err)
	}
	return nil
}

func (e *Engine) validateStepUpsert(
	cat *api.CatalogState, newStep *api.Step, children func(*api.Step) (*api.Goals, error),
) error {
	if err := call.Perform(
		call.WithArgs(e.validateSpaceSubFlows, cat, newStep),
		call.WithArgs(validateStepFeeds, cat, newStep),
		call.WithArgs(e.checkStepSchemas, cat.Schemas, newStep),
		func() error { return detectStepCycles(cat, newStep, children) },
	); err != nil {
		return fmt.Errorf("%w: %w", api.ErrInvalidStep, err)
	}
	return nil
}

func (tx storeTx) catalogTx(fn func(*catalogTx) error) (api.CatalogState, error) {
	return tx.Exec(tx.catalogExec, events.CatalogKey,
		func(_ api.CatalogState, ag *CatalogAggregator) error {
			return fn(&catalogTx{
				storeTx: tx,
				ag:      ag,
			})
		},
	)
}

func (tx *catalogTx) register(newStep *api.Step) error {
	newStep, err := tx.prepareStep(newStep)
	if err != nil {
		return err
	}
	cat := tx.ag.Value()
	if old, ok := cat.Steps[newStep.ID]; ok {
		if old.Equal(newStep) {
			return nil
		}
		return fmt.Errorf("%w: %s", api.ErrStepExists, newStep.ID)
	}
	err = tx.validateStepUpsert(&cat, newStep, tx.steps.Children)
	if err != nil {
		return err
	}
	return tx.raiseStepRegisteredEvent(newStep)
}

func (tx *catalogTx) update(newStep *api.Step) error {
	newStep, err := tx.prepareStep(newStep)
	if err != nil {
		return err
	}
	cat := tx.ag.Value()
	old, ok := cat.Steps[newStep.ID]
	if !ok {
		return fmt.Errorf("%w: %s", api.ErrStepNotFound, newStep.ID)
	}
	if old.Equal(newStep) {
		return nil
	}
	err = tx.validateStepUpsert(&cat, newStep, tx.steps.Children)
	if err != nil {
		return err
	}
	return tx.raiseStepUpdatedEvent(newStep)
}

func (tx *catalogTx) remove(sid api.StepID) error {
	cat := tx.ag.Value()
	if ref, ok := spaceSubFlowGoal(&cat, sid); ok {
		return fmt.Errorf("%w: %s", ErrSubFlowGoalInUse, ref)
	}
	var spaces []api.SpaceID
	if oldStep, ok := cat.Steps[sid]; ok {
		var err error
		spaces, err = tx.matchingSpaceIDs(&cat, oldStep)
		if err != nil {
			return err
		}
	}
	return events.Raise(tx.ag, api.EventTypeStepUnregistered,
		api.StepUnregisteredEvent{
			StepID: sid,
			Spaces: spaces,
		},
	)
}

func (tx *catalogTx) prepareStep(st *api.Step) (*api.Step, error) {
	st = st.WithWorkDefaults(&tx.config.Work)
	st.Tags = st.Tags.Normalize()
	if err := tx.validateStep(st); err != nil {
		return nil, err
	}
	return st, nil
}

func (tx *catalogTx) raiseStepRegisteredEvent(st *api.Step) error {
	return tx.raiseStepEvent(st, func(spaces []api.SpaceID) error {
		return events.Raise(tx.ag, api.EventTypeStepRegistered,
			api.StepRegisteredEvent{
				Step:   st,
				Spaces: spaces,
			},
		)
	})
}

func (tx *catalogTx) raiseStepUpdatedEvent(st *api.Step) error {
	return tx.raiseStepEvent(st, func(spaces []api.SpaceID) error {
		return events.Raise(tx.ag, api.EventTypeStepUpdated,
			api.StepUpdatedEvent{
				Step:   st,
				Spaces: spaces,
			},
		)
	})
}

// raiseStepEvent raises the event and records the step's health in one transaction, so a registered
// step always has the health it implies
func (tx *catalogTx) raiseStepEvent(st *api.Step, raise func([]api.SpaceID) error) error {
	cat := tx.ag.Value()
	spaces, err := tx.matchingSpaceIDs(&cat, st)
	if err != nil {
		return err
	}
	if err := raise(spaces); err != nil {
		return err
	}
	return resetStepHealth(tx.storeTx, st)
}

func resetStepHealth(tx storeTx, st *api.Step) error {
	h, err := tx.steps.Health(st)
	if err != nil {
		return err
	}
	return updateStepHealth(tx, st.ID, h.Status, h.Error)
}

func stepsIncluding(cat *api.CatalogState, newStep *api.Step) api.Steps {
	return cat.Steps.Set(newStep.ID, newStep)
}
