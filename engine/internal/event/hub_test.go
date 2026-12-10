package event_test

import (
	"testing"
	"time"

	"github.com/argyll-systems/caravan/closer"
	"github.com/argyll-systems/timebox"
	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/event"
)

const (
	eventWait = time.Second
	idleWait  = 100 * time.Millisecond
)

func TestHubPublishOrder(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewConsumer()
	defer consumer.Close()

	evs := []*timebox.Event{
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0),
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 1),
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 2),
	}

	ch := consumer.Receive()
	h.Publish(evs...)

	for i, want := range evs {
		select {
		case got := <-ch:
			assert.Equal(t, want.Sequence, got.Sequence, "index %d", i)
			assert.Equal(t, want.Type, got.Type, "index %d", i)
		case <-time.After(eventWait):
			t.Fatalf("timeout waiting for event %d", i)
		}
	}
}

func TestHubAggregateIDs(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewAggregatesConsumer([]timebox.AggregateID{
		timebox.NewAggregateID("flow", "a"),
		timebox.NewAggregateID("flow", "b"),
	})
	defer consumer.Close()

	ch := consumer.Receive()
	h.Publish(
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0),
		newEvent("incremented", timebox.NewAggregateID("flow", "b"), 1),
		newEvent("incremented", timebox.NewAggregateID("engine", "x"), 2),
	)

	for range 2 {
		select {
		case ev := <-ch:
			assert.Equal(t, timebox.ID("flow"), ev.AggregateID.Type)
		case <-time.After(eventWait):
			t.Fatal("timeout waiting for flow event")
		}
	}

	select {
	case ev := <-ch:
		t.Fatalf("unexpected event for %v", ev.AggregateID)
	case <-time.After(idleWait):
	}
}

func TestHubTypeFilterWithAggregate(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewAggregateConsumer(timebox.NewAggregateID("flow", "a"), "incremented")
	defer consumer.Close()

	ch := consumer.Receive()
	h.Publish(
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0),
		newEvent("decremented", timebox.NewAggregateID("flow", "a"), 1),
		newEvent("incremented", timebox.NewAggregateID("engine", "x"), 2),
	)

	select {
	case ev := <-ch:
		assert.Equal(t, timebox.EventType("incremented"), ev.Type)
		assert.Equal(t, timebox.ID("flow"), ev.AggregateID.Type)
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for filtered event")
	}

	select {
	case ev := <-ch:
		t.Fatalf("unexpected event for %v", ev.AggregateID)
	case <-time.After(idleWait):
	}
}

func TestHubTypeOnly(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewTypeConsumer("incremented")
	defer consumer.Close()

	ch := consumer.Receive()
	h.Publish(
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0),
		newEvent("decremented", timebox.NewAggregateID("engine", "x"), 1),
	)

	select {
	case ev := <-ch:
		assert.Equal(t, timebox.EventType("incremented"), ev.Type)
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for increment event")
	}

	select {
	case ev := <-ch:
		t.Fatalf("unexpected event for %v", ev.AggregateID)
	case <-time.After(idleWait):
	}
}

func TestHubUnsubscribe(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewAggregateConsumer(timebox.NewAggregateID("flow", "a"))
	ch := consumer.Receive()

	h.Publish(newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0))
	select {
	case <-ch:
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for first event")
	}

	consumer.Close()
	h.Publish(newEvent("incremented", timebox.NewAggregateID("flow", "a"), 1))

	select {
	case _, ok := <-ch:
		assert.False(t, ok)
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for consumer close")
	}
}

func TestHubCloseUnblocksFilteredSend(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewAggregatesConsumer([]timebox.AggregateID{
		timebox.NewAggregateID("flow", "a"),
		timebox.NewAggregateID("flow", "b"),
	})
	ch := consumer.Receive()

	h.Publish(
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0),
		newEvent("incremented", timebox.NewAggregateID("flow", "b"), 1),
	)

	select {
	case <-ch:
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for first event")
	}

	consumer.Close()

	deadline := time.After(eventWait)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("timeout waiting for consumer close")
		}
	}
}

func TestHubMultipleAggregates(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewAggregatesConsumer([]timebox.AggregateID{
		timebox.NewAggregateID("flow", "a"),
		timebox.NewAggregateID("engine", "x"),
	})
	defer consumer.Close()

	ch := consumer.Receive()
	h.Publish(
		newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0),
		newEvent("incremented", timebox.NewAggregateID("engine", "x"), 1),
	)

	got := make([]timebox.ID, 0, 2)
	for range 2 {
		select {
		case ev := <-ch:
			got = append(got, ev.AggregateID.Type)
		case <-time.After(eventWait):
			t.Fatal("timeout waiting for event")
		}
	}
	assert.ElementsMatch(t, []timebox.ID{"flow", "engine"}, got)
}

func TestHubNoSubscribers(t *testing.T) {
	h := event.NewHub()
	h.Publish(newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0))
}

func TestHubPublishNonBlocking(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewConsumer()
	defer consumer.Close()

	done := make(chan struct{})
	go func() {
		h.Publish(newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(eventWait):
		t.Fatal("publish blocked on inactive consumer")
	}
}

func TestHubClose(t *testing.T) {
	h := event.NewHub()
	h.Close()

	assert.True(t, closer.IsClosed(h))

	h.Close()
	assert.True(t, closer.IsClosed(h))
}

func TestHubConsumerFiltersOtherAggregate(t *testing.T) {
	h := event.NewHub()
	flows := h.NewAggregateConsumer(timebox.NewAggregateID("flow", "a"))
	defer flows.Close()
	engines := h.NewAggregateConsumer(timebox.NewAggregateID("engine", "x"))
	defer engines.Close()

	flowCh := flows.Receive()
	engineCh := engines.Receive()
	h.Publish(newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0))

	select {
	case ev := <-flowCh:
		assert.Equal(t, timebox.ID("flow"), ev.AggregateID.Type)
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for event")
	}

	select {
	case ev := <-engineCh:
		t.Fatalf("unexpected event %v", ev.AggregateID)
	case <-time.After(idleWait):
	}
}

func TestHubConsumerFiltersOtherType(t *testing.T) {
	h := event.NewHub()
	id := timebox.NewAggregateID("flow", "a")
	started := h.NewAggregateConsumer(id, "started")
	defer started.Close()
	stopped := h.NewAggregateConsumer(id, "stopped")
	defer stopped.Close()

	startedCh := started.Receive()
	stoppedCh := stopped.Receive()
	h.Publish(newEvent("started", timebox.NewAggregateID("flow", "a"), 0))

	select {
	case ev := <-startedCh:
		assert.Equal(t, timebox.EventType("started"), ev.Type)
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for event")
	}

	select {
	case ev := <-stoppedCh:
		t.Fatalf("unexpected event %v", ev.Type)
	case <-time.After(idleWait):
	}
}

func TestHubUnsubscribeSharedAggregate(t *testing.T) {
	h := event.NewHub()
	id := timebox.NewAggregateID("flow", "a")
	first := h.NewAggregateConsumer(id)
	second := h.NewAggregateConsumer(id)
	defer second.Close()

	ch := second.Receive()
	first.Close()
	h.Publish(newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0))

	select {
	case ev := <-ch:
		assert.Equal(t, timebox.ID("flow"), ev.AggregateID.Type)
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for event")
	}
}

func TestHubOtherAggregate(t *testing.T) {
	h := event.NewHub()
	consumer := h.NewAggregateConsumer(timebox.NewAggregateID("flow", "b"))
	defer consumer.Close()

	ch := consumer.Receive()
	h.Publish(newEvent("incremented", timebox.NewAggregateID("flow", "a"), 0))

	select {
	case ev := <-ch:
		t.Fatalf("unexpected event %v", ev.AggregateID)
	case <-time.After(idleWait):
	}
}

func TestHubLateConsumerSkipsEarlierEvents(t *testing.T) {
	h := event.NewHub()
	id := timebox.NewAggregateID("flow", "a")
	early := h.NewAggregateConsumer(id)
	defer early.Close()
	h.Publish(newEvent("incremented", id, 0))

	late := h.NewAggregateConsumer(id)
	defer late.Close()
	ch := late.Receive()
	h.Publish(newEvent("incremented", id, 1))

	select {
	case ev := <-ch:
		assert.Equal(t, int64(1), ev.Sequence)
	case <-time.After(eventWait):
		t.Fatal("timeout waiting for event")
	}
}

func newEvent(typ timebox.EventType, agg timebox.AggregateID, seq int64) *timebox.Event {
	return &timebox.Event{
		Type:        typ,
		AggregateID: agg,
		Sequence:    seq,
	}
}
