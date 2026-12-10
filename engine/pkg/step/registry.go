// Package step defines the contract between Argyll and step implementations
package step

import (
	"errors"
	"fmt"
	"maps"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

type (
	// Registry answers which handler runs a step
	Registry struct {
		handlers Handlers
	}

	// Handlers maps each step type to the implementation that runs it
	Handlers api.Map[api.StepType, *Handler]

	// Handler describes the capabilities supplied by a step implementation. An Inline handler's
	// Invoke runs in the transaction starting its work and reruns on retry, so it must be pure,
	// bounded, and free of I/O
	Handler struct {
		Validate   ValidateFunc
		Invoke     WorkFunc
		Health     HealthFunc
		Children   ChildrenFunc
		Compensate WorkFunc
		Inline     bool
	}

	// ValidateFunc validates step-type-specific configuration
	ValidateFunc func(*api.Step) error

	// WorkFunc runs a step's work item, or reverses a completed one when it compensates, in which
	// case it receives only the compensated attributes
	WorkFunc func(Runtime, *api.Step, api.Args, api.Token) error

	// Runtime exposes engine services available during work execution. RetryWork lets the work's
	// retry settings try again and FailWork never does
	Runtime interface {
		FlowID() api.FlowID
		StepID() api.StepID
		Metadata() api.Metadata
		Schemas() api.Schemas
		CompleteWork(api.Token, api.Args) error
		RetryWork(api.Token, error) error
		FailWork(api.Token, error) error
		UpdateHealth(api.HealthStatus, error) error
	}

	// HealthFunc reports whether a step can currently run
	HealthFunc func(*api.Step) api.HealthState

	// ChildrenFunc reports the goal sets a step expands into
	ChildrenFunc func(*api.Step) *api.Goals
)

var (
	ErrCompensatorRequired = errors.New("compensator required")
)

// NewRegistry freezes a handler set for lock-free lookup
func NewRegistry(handlers Handlers) *Registry {
	return &Registry{handlers: maps.Clone(handlers)}
}

// Lookup returns the handler registered for a step type
func (r *Registry) Lookup(stepType api.StepType) (*Handler, error) {
	handler, ok := r.handlers[stepType]
	if !ok {
		return nil, fmt.Errorf("%w: %s", api.ErrInvalidStepType, stepType)
	}
	return handler, nil
}

// Validate dispatches step-type-specific validation to the handler
func (r *Registry) Validate(st *api.Step) error {
	handler, err := r.Lookup(st.Type)
	if err != nil {
		return err
	}
	if st.CanCompensate() && handler.Compensate == nil {
		return ErrCompensatorRequired
	}
	if handler.Validate == nil {
		return nil
	}
	return handler.Validate(st)
}

// Health reports a step's health, unknown when the handler evaluates none
func (r *Registry) Health(st *api.Step) (api.HealthState, error) {
	handler, err := r.Lookup(st.Type)
	if err != nil {
		return api.HealthState{}, err
	}
	if handler.Health == nil {
		return api.HealthState{Status: api.HealthUnknown}, nil
	}
	return handler.Health(st), nil
}

// Children returns the goal sets a step expands into
func (r *Registry) Children(st *api.Step) (*api.Goals, error) {
	handler, err := r.Lookup(st.Type)
	if err != nil || handler.Children == nil {
		return nil, err
	}
	return handler.Children(st), nil
}

// Compensator returns the step's compensation, nil when it has none
func (r *Registry) Compensator(st *api.Step) (WorkFunc, error) {
	handler, err := r.Lookup(st.Type)
	if err != nil || !st.CanCompensate() {
		return nil, err
	}
	return handler.Compensate, nil
}

// With returns a copy of the handlers extended by others, where a later set replaces a step type an
// earlier one registers
func (h Handlers) With(others ...Handlers) Handlers {
	return api.Apply(h, others...)
}
