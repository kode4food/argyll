package engine

import (
	"fmt"
	"slices"

	"github.com/argyll-systems/argyll/engine/internal/engine/script"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
)

var (
	ErrSpaceInUse        = api.NewProblemError(api.ProblemInUse, "space in use")
	ErrSpaceGoalExcluded = api.NewProblemError(api.ProblemInUse, "goal not in space")
)

// RegisterSpace persists a new planning space
func (e *Engine) RegisterSpace(sp api.Space) error {
	sp, err := e.prepareSpace(sp)
	if err != nil {
		return err
	}
	return e.catalogTx(func(tx *catalogTx) error {
		cat := tx.ag.Value()
		old, ok := cat.Spaces.Defined[sp.ID]
		if !ok {
			ids, err := e.selectSpaceSteps(cat.Steps, sp)
			if err != nil {
				return err
			}
			return events.Raise(tx.ag, api.EventTypeSpaceRegistered,
				api.SpaceRegisteredEvent{
					Space:   sp,
					StepIDs: ids,
				},
			)
		}
		if old.Equal(sp) {
			return nil
		}
		return fmt.Errorf("%w: %s", api.ErrSpaceExists, sp.ID)
	})
}

// PreviewSpace prepares an unsaved Space and returns it with selected Step IDs
func (e *Engine) PreviewSpace(sp api.Space) (api.SpacePreviewResponse, error) {
	sp, err := e.prepareSelector(sp)
	if err != nil {
		return api.SpacePreviewResponse{}, err
	}
	cat, err := e.GetCatalogState()
	if err != nil {
		return api.SpacePreviewResponse{}, err
	}
	ids, err := e.selectSpaceSteps(cat.Steps, sp)
	if err != nil {
		return api.SpacePreviewResponse{}, err
	}
	return api.SpacePreviewResponse{
		Space:   sp,
		StepIDs: ids,
	}, nil
}

// ListSpaces returns all planning spaces
func (e *Engine) ListSpaces() ([]api.Space, error) {
	cat, err := e.GetCatalogState()
	if err != nil {
		return nil, err
	}
	res := make([]api.Space, 0, len(cat.Spaces.Defined))
	for _, sp := range cat.Spaces.Defined {
		res = append(res, sp)
	}
	return res, nil
}

// UpdateSpace persists changes to an existing planning space
func (e *Engine) UpdateSpace(sp api.Space) error {
	sp, err := e.prepareSpace(sp)
	if err != nil {
		return err
	}
	return e.catalogTx(func(tx *catalogTx) error {
		cat := tx.ag.Value()
		old, ok := cat.Spaces.Defined[sp.ID]
		if !ok {
			return fmt.Errorf("%w: %s", api.ErrSpaceNotFound, sp.ID)
		}
		if old.Equal(sp) {
			return nil
		}
		if err := e.validateSpaceGoals(&cat, sp); err != nil {
			return err
		}
		ids, err := e.selectSpaceSteps(cat.Steps, sp)
		if err != nil {
			return err
		}
		return events.Raise(tx.ag, api.EventTypeSpaceUpdated,
			api.SpaceUpdatedEvent{
				Space:   sp,
				StepIDs: ids,
			},
		)
	})
}

// UnregisterSpace removes a planning space
func (e *Engine) UnregisterSpace(spaceID api.SpaceID) error {
	return e.catalogTx(func(tx *catalogTx) error {
		cat := tx.ag.Value()
		if _, ok := cat.Spaces.Defined[spaceID]; !ok {
			return fmt.Errorf("%w: %s", api.ErrSpaceNotFound, spaceID)
		}
		if ref, ok := spaceSubFlow(&cat, spaceID); ok {
			return fmt.Errorf("%w: %s", ErrSpaceInUse, ref)
		}
		if ref, ok := spaceFeed(&cat, spaceID); ok {
			return fmt.Errorf("%w: feed %s", ErrSpaceInUse, ref)
		}
		return events.Raise(tx.ag, api.EventTypeSpaceUnregistered,
			api.SpaceUnregisteredEvent{SpaceID: spaceID},
		)
	})
}

func (e *Engine) matchingSpaceIDs(cat *api.CatalogState, st *api.Step) ([]api.SpaceID, error) {
	var res []api.SpaceID
	for id, sp := range cat.Spaces.Defined {
		matches, err := e.spaceMatches(sp, st)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", api.ErrInvalidSpace, err)
		}
		if matches {
			res = append(res, id)
		}
	}
	slices.Sort(res)
	return res, nil
}

func (e *Engine) prepareSpace(sp api.Space) (api.Space, error) {
	sp, err := e.prepareSelector(sp)
	if err != nil {
		return api.Space{}, err
	}
	if err := sp.Validate(); err != nil {
		return api.Space{}, fmt.Errorf("%w: %w", api.ErrInvalidSpace, err)
	}
	return sp, nil
}

func (e *Engine) prepareSelector(sp api.Space) (api.Space, error) {
	sp = sp.Normalize()
	if len(sp.QBE) > 0 {
		sp.Selector = script.QBESelector(sp.QBE)
	}
	if err := sp.ValidateSelector(); err != nil {
		return api.Space{}, fmt.Errorf("%w: %w", api.ErrInvalidSpace, err)
	}
	err := e.scripts.ValidatePredicate(script.MatchStep, sp.Selector)
	if err != nil {
		return api.Space{}, fmt.Errorf("%w: selector: %w", api.ErrInvalidSpace, err)
	}
	return sp, nil
}

func (e *Engine) selectSpaceSteps(steps api.Steps, sp api.Space) ([]api.StepID, error) {
	res := make([]api.StepID, 0)
	for id, st := range steps {
		matches, err := e.spaceMatches(sp, st)
		if err != nil {
			return nil, err
		}
		if matches {
			res = append(res, id)
		}
	}
	slices.Sort(res)
	return res, nil
}

func (e *Engine) spaceMatches(sp api.Space, st *api.Step) (bool, error) {
	tags := make([]any, len(st.Tags))
	for i, tag := range st.Tags {
		tags[i] = tag
	}
	attrs := make(map[string]any, len(st.Attributes))
	for name, attr := range st.Attributes {
		attrs[string(name)] = map[string]any{
			script.MatchAttributeRole:        string(attr.Role),
			script.MatchAttributeCompensated: attr.Compensated,
		}
	}
	return e.Matcher(sp.Selector, map[string]any{
		script.MatchTags:       tags,
		script.MatchType:       string(st.Type),
		script.MatchHandling:   string(st.DefaultedHandling()),
		script.MatchAttributes: attrs,
	})
}
