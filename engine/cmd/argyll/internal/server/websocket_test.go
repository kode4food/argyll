package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/argyll-systems/timebox"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/cmd/argyll/internal/server"
	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/internal/engine/scheduler"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/auth"
	"github.com/argyll-systems/argyll/engine/pkg/events"
)

type (
	testWebSocketEnv struct {
		Server *httptest.Server
		Env    *helpers.TestEngineEnv
		Conn   *websocket.Conn
	}

	serverWebSocketEnv struct {
		Server *httptest.Server
		Conn   *websocket.Conn
	}

	// expiringAuth authenticates every request as a reader whose token expires at a set time
	expiringAuth struct {
		expires time.Time
	}
)

const (
	wsReadTimeout  = 500 * time.Millisecond
	wsCloseTimeout = 200 * time.Millisecond
	wsStateTimeout = 500 * time.Millisecond
)

func (e *testWebSocketEnv) Cleanup() {
	if e.Conn != nil {
		_ = e.Conn.Close()
	}
	if e.Server != nil {
		e.Server.Close()
	}
	if e.Env != nil {
		e.Env.Cleanup()
	}
}

func (e *serverWebSocketEnv) Cleanup() {
	if e.Conn != nil {
		_ = e.Conn.Close()
	}
	if e.Server != nil {
		e.Server.Close()
	}
}

func TestSocket(t *testing.T) {
	env := testWebSocket(t, nil)
	defer env.Cleanup()

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
	_, _, err := env.Conn.ReadMessage()
	assert.Error(t, err)
}

func TestMalformedSubscription(t *testing.T) {
	for _, ids := range [][][]string{
		{{"flow", "id", "extra"}},
		{{}},
		{{"flow", ""}},
		{{"", "key"}},
		{{"flow"}},
		{{"catalog"}, {"flow", "id", "extra"}},
	} {
		t.Run(fmt.Sprint(ids), func(t *testing.T) {
			env := testWebSocket(t, nil)
			defer env.Cleanup()
			err := env.Conn.WriteJSON(api.SubscribeRequest{
				Type: "subscribe",
				Data: api.ClientSubscription{
					SubscriptionID: "invalid",
					AggregateIDs:   ids,
				},
			})
			assert.NoError(t, err)
			_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
			_, _, err = env.Conn.ReadMessage()
			assert.Error(t, err)
		})
	}
}

func TestClientReceivesEvent(t *testing.T) {
	for _, id := range []api.FlowID{"wf-123", "wf-123:step-1:token"} {
		t.Run(string(id), func(t *testing.T) {
			getState := func(aggID timebox.AggregateID) (any, int64, error) {
				return api.FlowState{ID: id}, 0, nil
			}

			env := testWebSocket(t, getState)
			defer env.Cleanup()

			sub := api.SubscribeRequest{
				Type: "subscribe",
				Data: api.ClientSubscription{
					SubscriptionID: "sub-1",
					AggregateIDs:   [][]string{{events.FlowPrefix, string(id)}},
					IncludeState:   true,
				},
			}
			err := env.Conn.WriteJSON(sub)
			assert.NoError(t, err)

			_ = env.Conn.SetReadDeadline(scheduler.Now().Add(500 * time.Millisecond))
			var stateMsg api.SubscribedResult
			err = env.Conn.ReadJSON(&stateMsg)
			assert.NoError(t, err)

			err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
				Type: api.EventTypeFlowStarted,
				Data: wsFlowStarted(id, "step-1"),
			})
			assert.NoError(t, err)

			_ = env.Conn.SetReadDeadline(scheduler.Now().Add(500 * time.Millisecond))
			var wsEvent api.WebSocketEvent
			err = env.Conn.ReadJSON(&wsEvent)
			assert.NoError(t, err)

			assert.Equal(t, api.EventTypeFlowStarted, wsEvent.Type)
			var data api.FlowStartedEvent
			err = json.Unmarshal(wsEvent.Data, &data)
			assert.NoError(t, err)
			assert.Equal(t, id, data.FlowID)
		})
	}
}

func TestClientFiltersEventsByType(t *testing.T) {
	getState := func(aggID timebox.AggregateID) (any, int64, error) {
		return api.FlowState{ID: "wf-123"}, 0, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()
	id := api.FlowID("wf-123")

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
			IncludeState:   true,
			EventTypes:     []api.EventType{api.EventTypeFlowStarted},
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsStateTimeout))
	var stateMsg api.SubscribedResult
	err = env.Conn.ReadJSON(&stateMsg)
	assert.NoError(t, err)

	err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeStepStarted,
		Data: wsStepStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	var wsEvent api.WebSocketEvent
	err = env.Conn.ReadJSON(&wsEvent)
	assert.NoError(t, err)
	assert.Equal(t, api.EventTypeFlowStarted, wsEvent.Type)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
	_, _, err = env.Conn.ReadMessage()
	assert.Error(t, err)
}

func TestClientAggregateEvents(t *testing.T) {
	getState := func(id timebox.AggregateID) (any, int64, error) {
		assert.Fail(t, "multi-aggregate subscribe should not load state")
		return nil, 0, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs: [][]string{
				{events.FlowPrefix, "wf-123"},
				{events.FlowPrefix, "wf-456"},
			},
			IncludeState: false,
			EventTypes:   []api.EventType{api.EventTypeFlowStarted},
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	var ack api.SubscribedResult
	err = env.Conn.ReadJSON(&ack)
	assert.NoError(t, err)

	err = env.Env.RaiseFlowEvents("wf-123", helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted("wf-123", "step-1"),
	})
	assert.NoError(t, err)

	err = env.Env.RaiseFlowEvents("wf-456", helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted("wf-456", "step-1"),
	})
	assert.NoError(t, err)

	var wsEvent api.WebSocketEvent
	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	err = env.Conn.ReadJSON(&wsEvent)
	assert.NoError(t, err)
	got := [][]string{append([]string{}, wsEvent.AggregateID...)}

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	err = env.Conn.ReadJSON(&wsEvent)
	assert.NoError(t, err)
	got = append(got, append([]string{}, wsEvent.AggregateID...))

	assert.ElementsMatch(t, [][]string{
		{events.FlowPrefix, "wf-123"},
		{events.FlowPrefix, "wf-456"},
	}, got)
}

func TestClientManyAggregates(t *testing.T) {
	getState := func(id timebox.AggregateID) (any, int64, error) {
		assert.Fail(t, "multi-aggregate subscribe should not load state")
		return nil, 0, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	aggregateIDs := make([][]string, 0, 200)
	for i := range 200 {
		aggregateIDs = append(aggregateIDs, []string{events.FlowPrefix, "wf-" + strconv.Itoa(i)})
	}

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   aggregateIDs,
			IncludeState:   false,
			EventTypes:     []api.EventType{api.EventTypeFlowStarted},
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	var ack api.SubscribedResult
	err = env.Conn.ReadJSON(&ack)
	assert.NoError(t, err)

	err = env.Env.RaiseFlowEvents("wf-199", helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted("wf-199", "step-1"),
	})
	assert.NoError(t, err)

	var wsEvent api.WebSocketEvent
	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	err = env.Conn.ReadJSON(&wsEvent)
	assert.NoError(t, err)
	assert.Equal(t, []string{events.FlowPrefix, "wf-199"}, wsEvent.AggregateID)
}

func TestMessageInvalid(t *testing.T) {
	env := testWebSocket(t, nil)
	defer env.Cleanup()
	id := api.FlowID("wf-123")

	err := env.Conn.WriteMessage(websocket.TextMessage, []byte("invalid json"))
	assert.NoError(t, err)

	err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
	var wsEvent api.WebSocketEvent
	err = env.Conn.ReadJSON(&wsEvent)
	assert.Error(t, err)
}

func TestMessageNonSubscribe(t *testing.T) {
	env := testWebSocket(t, nil)
	defer env.Cleanup()
	id := api.FlowID("wf-123")

	sub := api.SubscribeRequest{
		Type: "other",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
	var wsEvent api.WebSocketEvent
	err = env.Conn.ReadJSON(&wsEvent)
	assert.Error(t, err)
}

func TestSubscribeStateSendsState(t *testing.T) {
	fl := api.FlowState{
		ID:     "wf-123",
		Status: api.FlowActive,
	}

	getState := func(id timebox.AggregateID) (any, int64, error) {
		assert.Equal(t, events.FlowKey("wf-123"), id)
		return fl, 5, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
			IncludeState:   true,
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(500 * time.Millisecond))
	var stateMsg api.SubscribedResult
	err = env.Conn.ReadJSON(&stateMsg)
	assert.NoError(t, err)
	assert.Equal(t, "subscribed", stateMsg.Type)
	item := subscribedItem(t, stateMsg)
	assert.Equal(t, []string{events.FlowPrefix, "wf-123"}, item.AggregateID)
	assert.Equal(t, int64(5), item.Sequence)

	var receivedState api.FlowState
	err = json.Unmarshal(item.Data, &receivedState)
	assert.NoError(t, err)
	assert.Equal(t, api.FlowID("wf-123"), receivedState.ID)
	assert.Equal(t, api.FlowActive, receivedState.Status)
}

func TestStaleEventsFiltered(t *testing.T) {
	getState := func(aggID timebox.AggregateID) (any, int64, error) {
		return api.FlowState{ID: "wf-123"}, 1, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()
	id := api.FlowID("wf-123")

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
			IncludeState:   true,
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(500 * time.Millisecond))
	var stateMsg api.SubscribedResult
	err = env.Conn.ReadJSON(&stateMsg)
	assert.NoError(t, err)
	item := subscribedItem(t, stateMsg)
	assert.Equal(t, int64(1), item.Sequence)

	// Send stale event (sequence 5 < minSequence 10)
	err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	// Send fresh event (sequence 10 >= minSequence 10)
	err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeStepStarted,
		Data: wsStepStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	// Should only receive the fresh event
	var wsEvent api.WebSocketEvent
	err = env.Conn.ReadJSON(&wsEvent)
	assert.NoError(t, err)
	assert.Equal(t, api.EventTypeStepStarted, wsEvent.Type)
	var stepData api.StepStartedEvent
	err = json.Unmarshal(wsEvent.Data, &stepData)
	assert.NoError(t, err)
	assert.Equal(t, api.StepID("step-1"), stepData.StepID)
}

func TestSubscribeStateWithError(t *testing.T) {
	getState := func(id timebox.AggregateID) (any, int64, error) {
		return nil, 0, assert.AnError
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
			IncludeState:   true,
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
	_, _, err = env.Conn.ReadMessage()
	assert.Error(t, err)
}

func TestSubscribeStateMissingFlow(t *testing.T) {
	getState := func(id timebox.AggregateID) (any, int64, error) {
		return nil, 0, api.ErrFlowNotFound
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-404"}},
			IncludeState:   true,
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(500 * time.Millisecond))
	var msg api.SubscribedResult
	err = env.Conn.ReadJSON(&msg)
	assert.NoError(t, err)
	assert.Equal(t, "subscribed", msg.Type)
	assert.Empty(t, msg.Items)

	err = env.Conn.WriteJSON(api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-2",
			AggregateIDs:   [][]string{{events.CatalogPrefix}},
		},
	})
	assert.NoError(t, err)
}

func TestSubscribeNoID(t *testing.T) {
	getStateCalled := false
	getState := func(id timebox.AggregateID) (any, int64, error) {
		getStateCalled = true
		return nil, 0, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			EventTypes:     []api.EventType{api.EventTypeFlowStarted},
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	assert.False(t, getStateCalled)
}

func TestSubscribeTooManyIDs(t *testing.T) {
	getState := func(id timebox.AggregateID) (any, int64, error) {
		assert.Equal(t, events.FlowKey("wf-valid"), id)
		return api.FlowState{ID: "wf-valid"}, 1, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	ids := make([][]string, server.MaxSubscriptionIDs+1)
	for i := range ids {
		ids[i] = []string{events.FlowPrefix, fmt.Sprintf("wf-%d", i)}
	}
	err := env.Conn.WriteJSON(api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-big",
			AggregateIDs:   ids,
			IncludeState:   true,
		},
	})
	assert.NoError(t, err)

	err = env.Conn.WriteJSON(api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-ok",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-valid"}},
			IncludeState:   true,
		},
	})
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(500 * time.Millisecond))
	var msg api.SubscribedResult
	assert.NoError(t, env.Conn.ReadJSON(&msg))
	assert.Equal(t, "sub-ok", msg.SubscriptionID)
}

func TestClientPongHandler(t *testing.T) {
	getState := func(id timebox.AggregateID) (any, int64, error) {
		return api.FlowState{ID: "wf-123"}, 0, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()

	err := env.Conn.WriteMessage(websocket.PongMessage, []byte("pong"))
	assert.NoError(t, err)

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
			IncludeState:   true,
		},
	}
	err = env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	var stateMsg api.SubscribedResult
	err = env.Conn.ReadJSON(&stateMsg)
	assert.NoError(t, err)
	item := subscribedItem(t, stateMsg)
	assert.Equal(t, []string{events.FlowPrefix, "wf-123"}, item.AggregateID)
}

func TestClientUnsubscribeStopsEvents(t *testing.T) {
	getState := func(aggID timebox.AggregateID) (any, int64, error) {
		return api.FlowState{ID: "wf-123"}, 0, nil
	}

	env := testWebSocket(t, getState)
	defer env.Cleanup()
	id := api.FlowID("wf-123")

	sub := api.SubscribeRequest{
		Type: "subscribe",
		Data: api.ClientSubscription{
			SubscriptionID: "sub-1",
			AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
			IncludeState:   true,
		},
	}
	err := env.Conn.WriteJSON(sub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsStateTimeout))
	var stateMsg api.SubscribedResult
	err = env.Conn.ReadJSON(&stateMsg)
	assert.NoError(t, err)

	unsub := api.UnsubscribeRequest{
		Type: "unsubscribe",
		Data: api.ClientUnsubscription{
			SubscriptionID: "sub-1",
		},
	}
	err = env.Conn.WriteJSON(unsub)
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	var unsubAck api.UnsubscribedResult
	err = env.Conn.ReadJSON(&unsubAck)
	assert.NoError(t, err)
	assert.Equal(t, "unsubscribed", unsubAck.Type)

	err = env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
	_, _, err = env.Conn.ReadMessage()
	assert.Error(t, err)
}

func TestLateSubscriptionSkipsEarlierEvents(t *testing.T) {
	env := testWebSocket(t, nil)
	defer env.Cleanup()
	id := api.FlowID("wf-123")

	subscribe := func(subID string) {
		err := env.Conn.WriteJSON(api.SubscribeRequest{
			Type: "subscribe",
			Data: api.ClientSubscription{
				SubscriptionID: subID,
				AggregateIDs:   [][]string{{events.FlowPrefix, string(id)}},
			},
		})
		assert.NoError(t, err)
		_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsStateTimeout))
		var ack api.SubscribedResult
		assert.NoError(t, env.Conn.ReadJSON(&ack))
		assert.Equal(t, subID, ack.SubscriptionID)
	}

	subscribe("early")
	err := env.Env.RaiseFlowEvents(id, helpers.FlowEvent{
		Type: api.EventTypeFlowStarted,
		Data: wsFlowStarted(id, "step-1"),
	})
	assert.NoError(t, err)

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsReadTimeout))
	var started api.WebSocketEvent
	assert.NoError(t, env.Conn.ReadJSON(&started))
	assert.Equal(t, "early", started.SubscriptionID)

	subscribe("late")
	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(100 * time.Millisecond))
	_, _, err = env.Conn.ReadMessage()
	assert.Error(t, err)
}

func TestClientConsumerClosed(t *testing.T) {
	env := testWebSocket(t, nil)
	defer env.Cleanup()

	_ = env.Conn.Close()

	_ = env.Conn.SetReadDeadline(scheduler.Now().Add(wsCloseTimeout))
	_, _, err := env.Conn.ReadMessage()
	assert.Error(t, err)
}

func TestServerCloseWebSockets(t *testing.T) {
	withTestServerEnv(t, func(env *testServerEnv) {
		ws := testServerWebSocket(t, env.Server)
		defer ws.Cleanup()

		env.Server.CloseWebSockets()

		_ = ws.Conn.SetReadDeadline(scheduler.Now().Add(wsCloseTimeout))
		_, _, err := ws.Conn.ReadMessage()
		assert.Error(t, err)
	})
}

func TestSocketCallbackEngine(t *testing.T) {
	withTestServerEnv(t, func(env *testServerEnv) {
		ws := testServerWebSocket(t, env.Server)
		defer ws.Cleanup()

		sub := api.SubscribeRequest{
			Type: "subscribe",
			Data: api.ClientSubscription{
				SubscriptionID: "sub-1",
				AggregateIDs:   [][]string{{events.CatalogPrefix}},
				IncludeState:   true,
			},
		}
		err := ws.Conn.WriteJSON(sub)
		assert.NoError(t, err)

		_ = ws.Conn.SetReadDeadline(scheduler.Now().Add(wsStateTimeout))
		var stateMsg api.SubscribedResult
		err = ws.Conn.ReadJSON(&stateMsg)
		assert.NoError(t, err)
		item := subscribedItem(t, stateMsg)
		assert.Equal(t,
			[]string{events.CatalogPrefix, string(timebox.SingletonKey)},
			item.AggregateID)

		var cat api.CatalogState
		err = json.Unmarshal(item.Data, &cat)
		assert.NoError(t, err)
	})
}

func TestSocketCallbackCluster(t *testing.T) {
	withTestServerEnv(t, func(env *testServerEnv) {
		ws := testServerWebSocket(t, env.Server)
		defer ws.Cleanup()

		sub := api.SubscribeRequest{
			Type: "subscribe",
			Data: api.ClientSubscription{
				SubscriptionID: "sub-1",
				AggregateIDs:   [][]string{{events.ClusterPrefix}},
				IncludeState:   true,
			},
		}
		err := ws.Conn.WriteJSON(sub)
		assert.NoError(t, err)

		_ = ws.Conn.SetReadDeadline(scheduler.Now().Add(wsStateTimeout))
		var stateMsg api.SubscribedResult
		err = ws.Conn.ReadJSON(&stateMsg)
		assert.NoError(t, err)
		item := subscribedItem(t, stateMsg)
		assert.Equal(t,
			[]string{events.ClusterPrefix, string(timebox.SingletonKey)},
			item.AggregateID)

		var cluster api.ClusterState
		err = json.Unmarshal(item.Data, &cluster)
		assert.NoError(t, err)
	})
}

func TestSocketCallbackFlow(t *testing.T) {
	withTestServerEnv(t, func(env *testServerEnv) {
		err := env.Engine.StartPlan("wf-123", &api.ExecutionPlan{
			Steps: api.Steps{},
		})
		assert.NoError(t, err)

		ws := testServerWebSocket(t, env.Server)
		defer ws.Cleanup()

		sub := api.SubscribeRequest{
			Type: "subscribe",
			Data: api.ClientSubscription{
				SubscriptionID: "sub-1",
				AggregateIDs:   [][]string{{events.FlowPrefix, "wf-123"}},
				IncludeState:   true,
			},
		}
		err = ws.Conn.WriteJSON(sub)
		assert.NoError(t, err)

		_ = ws.Conn.SetReadDeadline(scheduler.Now().Add(wsStateTimeout))
		var stateMsg api.SubscribedResult
		err = ws.Conn.ReadJSON(&stateMsg)
		assert.NoError(t, err)
		item := subscribedItem(t, stateMsg)
		assert.Equal(t, []string{events.FlowPrefix, "wf-123"}, item.AggregateID)

		var fl api.FlowState
		err = json.Unmarshal(item.Data, &fl)
		assert.NoError(t, err)
		assert.Equal(t, api.FlowID("wf-123"), fl.ID)
	})
}

func TestSocketBadCallbackTarget(t *testing.T) {
	withTestServerEnv(t, func(env *testServerEnv) {
		ws := testServerWebSocket(t, env.Server)
		defer ws.Cleanup()

		singleton := string(timebox.SingletonKey)
		for _, aggregateID := range [][]string{{"invalid", singleton}} {
			sub := api.SubscribeRequest{
				Type: "subscribe",
				Data: api.ClientSubscription{
					SubscriptionID: "sub-1",
					AggregateIDs:   [][]string{aggregateID},
					IncludeState:   true,
				},
			}
			err := ws.Conn.WriteJSON(sub)
			assert.NoError(t, err)

			_ = ws.Conn.SetReadDeadline(scheduler.Now().Add(wsStateTimeout))
			var stateMsg api.SubscribedResult
			err = ws.Conn.ReadJSON(&stateMsg)
			assert.NoError(t, err)
			item := subscribedItem(t, stateMsg)
			assert.Equal(t, aggregateID, item.AggregateID)
			assert.Equal(t, json.RawMessage("null"), item.Data)
		}
	})
}

func TestSocketClosesAtTokenExpiry(t *testing.T) {
	if testing.Short() {
		t.Skip("waits on a real timer")
	}
	env := helpers.NewTestEngine(t)
	defer env.Cleanup()

	ws := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.HandleWebSocket(&server.WebSocketRequest{
			Hub:     env.EventHub,
			Writer:  w,
			Request: r,
		})
	})
	authn := expiringAuth{expires: time.Now().Add(wsCloseTimeout)}
	srv := httptest.NewServer(auth.Handler(ws, authn, auth.RoleReader))
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if !assert.NoError(t, err) {
		return
	}
	defer func() { _ = conn.Close() }()

	_ = conn.SetReadDeadline(time.Now().Add(wsReadTimeout + wsCloseTimeout))
	_, _, err = conn.ReadMessage()
	assert.True(t, websocket.IsCloseError(err, websocket.ClosePolicyViolation))
}

func (a expiringAuth) Authenticate(*http.Request) (*auth.Principal, error) {
	return &auth.Principal{
		Expires: a.expires,
		Roles:   []auth.Role{auth.RoleReader},
	}, nil
}

func testWebSocket(t *testing.T, getState server.StateFunc) *testWebSocketEnv {
	t.Helper()
	env := helpers.NewTestEngine(t)

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			server.HandleWebSocket(&server.WebSocketRequest{
				Hub:     env.EventHub,
				Writer:  w,
				Request: r,
				State:   getState,
			})
		},
	))

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	assert.NoError(t, err)

	return &testWebSocketEnv{
		Server: srv,
		Env:    env,
		Conn:   conn,
	}
}

func wsFlowStarted(fid api.FlowID, sid api.StepID) api.FlowStartedEvent {
	return api.FlowStartedEvent{
		FlowID:   fid,
		Plan:     wsPlan(sid),
		Init:     api.InitArgs{},
		Metadata: api.Metadata{},
	}
}

func wsStepStarted(fid api.FlowID, sid api.StepID) api.StepStartedEvent {
	return api.StepStartedEvent{
		FlowID:    fid,
		StepID:    sid,
		Inputs:    api.Args{},
		WorkItems: map[api.Token]api.Args{},
	}
}

func wsPlan(sid api.StepID) *api.ExecutionPlan {
	st := &api.Step{
		ID:   sid,
		Name: "ws-step",
		Type: api.StepTypeService,
		HTTP: &api.HTTPConfig{
			Invoke: api.HTTPAction{
				Endpoint: "http://test:8080",
				Mode:     api.ActionModeAsync,
			},
		},
	}
	return &api.ExecutionPlan{
		Goals: api.Goals{Steps: []api.StepID{sid}},
		Steps: api.Steps{sid: st},
	}
}

func testServerWebSocket(t *testing.T, srv *server.Server) *serverWebSocketEnv {
	t.Helper()

	router := srv.SetupRoutes()
	httpServer := httptest.NewServer(router)

	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/engine/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	assert.NoError(t, err)

	return &serverWebSocketEnv{
		Server: httpServer,
		Conn:   conn,
	}
}

func subscribedItem(t *testing.T, msg api.SubscribedResult) api.SubscribedItem {
	t.Helper()
	assert.Len(t, msg.Items, 1)
	return msg.Items[0]
}
