package engine

import (
	"errors"
	"maps"
	"slices"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
	"github.com/argyll-systems/argyll/engine/pkg/policy"
	"github.com/argyll-systems/argyll/engine/pkg/util"
)

var (
	ErrFeedFoldFailed = errors.New("feed fold failed")
)

// feedTx runs fn against one Feed version's aggregate inside the current store transaction
func (tx storeTx) feedTx(
	f *api.Feed, fn func(*FeedAggregator) error,
) (api.FeedState, error) {
	return tx.Exec(tx.feedExec, events.FeedKey(f.ID, f.Version()),
		func(_ api.FeedState, ag *FeedAggregator) error {
			return fn(ag)
		},
	)
}

// snapshotFeeds reads the values of the Feeds a plan's Steps consume
func (tx *flowTx) snapshotFeeds(pl *api.ExecutionPlan) (api.FeedValues, error) {
	res := api.FeedValues{}
	for _, st := range pl.Steps {
		for _, attr := range st.Attributes {
			if attr == nil || !attr.IsFeed() {
				continue
			}
			id := attr.FeedID()
			f := pl.Feeds[id].Feed
			if _, ok := res[id]; ok || f == nil {
				continue
			}
			state, err := tx.feedTx(f, func(*FeedAggregator) error {
				return nil
			})
			if err != nil {
				return nil, err
			}
			value, err := feedValue(f, state)
			if err != nil {
				return nil, err
			}
			res[id] = value
		}
	}
	return res, nil
}

type foldCompletedFeedsArgs struct {
	step    *api.Step
	outputs api.Args
	metrics api.Args
}

// foldCompletedFeeds folds a just-completed Step's metrics, and its outputs when nothing can
// compensate them, since they are final from this moment
func (tx *flowTx) foldCompletedFeeds(args foldCompletedFeedsArgs) error {
	if len(tx.Value().Plan.Feeds) == 0 {
		return nil
	}
	comp, err := tx.steps.Compensator(args.step)
	if err != nil {
		return err
	}
	if args.step.Type == api.StepTypeFlow {
		if comp == nil {
			if err := tx.foldFeeds(args.step.ID, args.outputs); err != nil {
				return err
			}
		}
		return tx.foldFlowStepMetrics(args.step.ID)
	}
	if comp != nil {
		return tx.foldFeeds(args.step.ID, args.metrics)
	}
	return tx.foldFeeds(args.step.ID, args.outputs.Apply(args.metrics))
}

// foldSettledFeeds folds, at deactivation, the outputs of completed Steps with a compensator whose
// work was not compensated
func (tx *flowTx) foldSettledFeeds() error {
	fl := tx.Value()
	if len(fl.Plan.Feeds) == 0 {
		return nil
	}
	for _, sid := range slices.Sorted(maps.Keys(fl.Executions)) {
		ex := fl.Executions[sid]
		st, ok := fl.Plan.Steps[sid]
		if !ok || !policy.StepSucceeded(ex.Status) {
			continue
		}
		comp, err := tx.steps.Compensator(st)
		if err != nil {
			return err
		}
		if comp == nil {
			continue
		}
		outputs := tx.collectStepOutputs(uncompensatedWork(ex.WorkItems), st)
		if err := tx.foldFeeds(sid, outputs); err != nil {
			return err
		}
	}
	return nil
}

// foldFlowStepMetrics folds a finished flow Step's metrics once every child flow it started has
// deactivated, since only then has every child reported its usage
func (tx *flowTx) foldFlowStepMetrics(sid api.StepID) error {
	fl := tx.Value()
	if fl.Plan == nil || len(fl.Plan.Feeds) == 0 {
		return nil
	}
	ex := fl.Executions[sid]
	outcome, ok := finishedOutcome(ex.Status)
	if !ok {
		return nil
	}
	done, err := tx.childrenDeactivated(sid, ex.WorkItems)
	if err != nil || !done {
		return err
	}
	return tx.foldFeeds(sid, tx.stepMetrics(fl.Plan.Steps[sid], outcome))
}

// foldParentStepMetrics gives the flow Step that started this flow its chance to fold metrics
func (tx *flowTx) foldParentStepMetrics() error {
	fl := tx.Value()
	target := &parentWork{}
	ok, err := parentMeta(&fl, target)
	if !ok || err != nil {
		return err
	}
	_, err = tx.flowTx(target.fs.FlowID, func(parentTx *flowTx) error {
		return parentTx.foldFlowStepMetrics(target.fs.StepID)
	})
	return err
}

func (tx *flowTx) childrenDeactivated(sid api.StepID, items api.WorkItems) (bool, error) {
	fs := api.FlowStep{
		FlowID: tx.flowID,
		StepID: sid,
	}
	for tkn := range items {
		child, err := tx.flowTx(childFlowID(fs, tkn), func(*flowTx) error {
			return nil
		})
		if err != nil {
			return false, err
		}
		if child.ID == "" || !child.DeactivatedAt.IsZero() {
			continue
		}
		return false, nil
	}
	return true, nil
}

// foldFeeds folds one Step's outputs into every Feed the plan sources from it
func (tx *flowTx) foldFeeds(sid api.StepID, outputs api.Args) error {
	fl := tx.Value()
	for _, id := range slices.Sorted(maps.Keys(fl.Plan.Feeds)) {
		pf := fl.Plan.Feeds[id]
		if !slices.Contains(pf.Sources, sid) {
			continue
		}
		f := pf.Feed
		matched := api.Args{}
		for _, name := range f.Attributes {
			if v, ok := outputs[name]; ok {
				matched[name] = v
			}
		}
		if len(matched) == 0 {
			continue
		}
		if err := tx.foldFeed(f, sid, matched); err != nil {
			return err
		}
	}
	return nil
}

func (tx *flowTx) foldFeed(f *api.Feed, sid api.StepID, outputs api.Args) error {
	version := f.Version()
	_, err := tx.feedTx(f, func(ag *FeedAggregator) error {
		current, err := feedValue(f, ag.Value())
		if err != nil {
			return err
		}
		next, err := tx.evaluateFold(f, outputs.Set(api.FeedCurrent, current))
		if err == nil {
			if util.EqualJSON(current, next) {
				return nil
			}
			err = events.Raise(ag, api.EventTypeFeedFolded,
				api.FeedFoldedEvent{
					Value:   next,
					FeedID:  f.ID,
					Version: version,
				},
			)
		}
		if err == nil {
			return nil
		}
		return events.Raise(ag, api.EventTypeFeedFoldFailed,
			api.FeedFoldFailedEvent{
				Outputs: outputs,
				FeedID:  f.ID,
				Version: version,
				FlowID:  tx.flowID,
				StepID:  sid,
				Error:   err.Error(),
			},
		)
	})
	return err
}

// evaluateFold runs a fold script with its bindings and returns the new value
func (e *Engine) evaluateFold(f *api.Feed, args api.Args) (any, error) {
	res, err := e.scripts.Evaluate(feedFoldStep(f), f.Fold, args)
	if err != nil {
		return nil, errors.Join(ErrFeedFoldFailed, err)
	}
	return res, nil
}

// feedFoldStep builds the synthetic Step a fold compiles against, exposing the Feed's current value
// and each of its Attributes
func feedFoldStep(f *api.Feed) *api.Step {
	attrs := api.AttributeSpecs{
		api.FeedCurrent: {Role: api.RoleRequired},
	}
	for _, name := range f.Attributes {
		attrs[name] = &api.AttributeSpec{Role: api.RoleRequired}
	}
	return &api.Step{
		ID:         api.StepID("feed:" + string(f.ID)),
		Attributes: attrs,
	}
}

// feedValue returns a Feed state's value, or the seed for a version that has never folded
func feedValue(f *api.Feed, state api.FeedState) (any, error) {
	if state.Version != "" {
		return state.Value, nil
	}
	return f.Seed()
}

// uncompensatedWork keeps the work whose effect still stands
func uncompensatedWork(items api.WorkItems) api.WorkItems {
	res := api.WorkItems{}
	for tkn, work := range items {
		if policy.WorkEffectStands(work.Status) {
			res[tkn] = work.SetStatus(api.WorkSucceeded)
		}
	}
	return res
}

func finishedOutcome(status api.StepStatus) (stepOutcome, bool) {
	switch {
	case policy.StepSucceeded(status):
		return outcomeSucceeded, true
	case policy.StepFailed(status):
		return outcomeFailed, true
	default:
		return 0, false
	}
}
