package api

import "errors"

// problemError is a sentinel error that names the problem type the engine API reports it as
type problemError struct {
	message     string
	problemType ProblemType
}

var (
	ErrInvalidStep           = NewProblemError(ProblemInvalid, "invalid step")
	ErrStepExists            = NewProblemError(ProblemExists, "step exists")
	ErrStepNotFound          = NewProblemError(ProblemNotFound, "step not found")
	ErrInvalidSpace          = NewProblemError(ProblemInvalid, "invalid space")
	ErrSpaceExists           = NewProblemError(ProblemExists, "space exists")
	ErrSpaceNotFound         = NewProblemError(ProblemNotFound, "space not found")
	ErrFlowExists            = NewProblemError(ProblemExists, "flow exists with a different plan")
	ErrFlowNotFound          = NewProblemError(ProblemNotFound, "flow not found")
	ErrGoalNotFound          = NewProblemError(ProblemNotFound, "goal step not found")
	ErrCircularDependency    = errors.New("circular dependency detected")
	ErrWorkItemNotFound      = errors.New("work item not found")
	ErrInvalidWorkTransition = errors.New("invalid work state transition")
)

// NewProblemError creates a sentinel error that the engine API reports as the problem type
func NewProblemError(typ ProblemType, msg string) error {
	return &problemError{
		message:     msg,
		problemType: typ,
	}
}

// ProblemTypeOf returns the problem type of the first problem error in err's chain. A wrapping
// error comes before the errors it wraps
func ProblemTypeOf(err error) (ProblemType, bool) {
	if pe, ok := errors.AsType[*problemError](err); ok {
		return pe.problemType, true
	}
	return "", false
}

func (p *problemError) Error() string {
	return p.message
}
