package api_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

func TestProblemTypeOf(t *testing.T) {
	inner := fmt.Errorf("%w: %w", api.ErrInvalidStep, api.ErrStepNotFound)
	outer := fmt.Errorf("context: %w", inner)
	for _, tc := range []struct {
		name string
		err  error
		typ  api.ProblemType
		ok   bool
	}{
		{name: "sentinel", err: api.ErrStepNotFound, typ: api.ProblemNotFound, ok: true},
		{name: "wrapper first", err: inner, typ: api.ProblemInvalid, ok: true},
		{name: "plain wrapper", err: outer, typ: api.ProblemInvalid, ok: true},
		{name: "untyped", err: errors.New("boom")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			typ, ok := api.ProblemTypeOf(tc.err)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.typ, typ)
		})
	}
}
