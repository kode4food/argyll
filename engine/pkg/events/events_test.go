package events_test

import (
	"encoding/json"
	"testing"

	"github.com/argyll-systems/timebox"
	"github.com/argyll-systems/timebox/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
)

func TestRaiseEnqueuesEvent(t *testing.T) {
	b := memory.Open()
	store, err := b.NewStore(timebox.Config{})
	require.NoError(t, err)
	defer func() { _ = b.Close() }()

	ex := store.Executor(
		func() int { return 0 }, timebox.Appliers[int]{}.Reduce,
	)

	id := timebox.NewAggregateID("flow", "flow-1")
	called := false
	_, err = ex.Exec(id,
		func(_ int, ag *timebox.Aggregator[int]) error {
			ag.OnSuccess(func(_ int, evs []*timebox.Event) {
				called = true
				if !assert.Len(t, evs, 1) {
					return
				}

				ev := evs[0]
				assert.Equal(t, timebox.EventType(api.EventTypeFlowStarted), ev.Type)
				assert.Equal(t, int64(0), ev.Sequence)
				assert.Equal(t, id, ev.AggregateID)

				var data api.FlowStartedEvent
				err := json.Unmarshal(ev.Data, &data)
				assert.NoError(t, err)
				assert.Equal(t, api.FlowID("flow-1"), data.FlowID)
			})
			return events.Raise(ag, api.EventTypeFlowStarted,
				api.FlowStartedEvent{FlowID: "flow-1"},
			)
		},
	)
	assert.NoError(t, err)
	assert.True(t, called)
}
