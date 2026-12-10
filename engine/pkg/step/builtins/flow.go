package builtins

import (
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/step"
)

// Flow returns the standard nested-flow handler
func Flow() *step.Handler {
	return &step.Handler{
		Children: func(st *api.Step) *api.Goals {
			if st.Flow == nil {
				return nil
			}
			return &st.Flow.Goals
		},
	}
}
