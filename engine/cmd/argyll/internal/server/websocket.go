package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/argyll-systems/timebox"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/argyll-systems/argyll/engine/internal/engine/scheduler"
	"github.com/argyll-systems/argyll/engine/internal/event"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/auth"
	"github.com/argyll-systems/argyll/engine/pkg/events"
	"github.com/argyll-systems/argyll/engine/pkg/log"
)

type (
	// WebSocketRequest contains the dependencies for a WebSocket connection
	WebSocketRequest struct {
		Hub      *event.Hub
		Writer   http.ResponseWriter
		Request  *http.Request
		State    StateFunc
		Register RegisterFunc
	}

	// Client represents a WebSocket client connection for event streaming
	Client struct {
		hub           *event.Hub
		conn          *websocket.Conn
		getState      StateFunc
		subscriptions map[string]*clientSubscription
		onClose       func(*Client)
		expires       time.Time
		done          chan struct{}
		closeOnce     sync.Once
		subMu         sync.Mutex
		writeMu       sync.Mutex
	}

	// StateFunc retrieves the current projected state and next sequence for an aggregate. The next
	// sequence is used by clients to detect sequence skew
	StateFunc func(timebox.AggregateID) (any, int64, error)

	// RegisterFunc registers a client with the caller
	RegisterFunc func(*Client)

	clientMessage struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}

	clientSubscription struct {
		minSeqs      map[timebox.AggregateID]int64
		consumer     *event.Consumer
		id           string
		aggregateIDs []timebox.AggregateID
		eventTypes   []timebox.EventType
		active       atomic.Bool
		includeState bool
	}
)

const (
	writeWait          = 10 * time.Second
	pongWait           = 60 * time.Second
	pingPeriod         = (pongWait * 9) / 10
	maxMessageSize     = 64 * 1024
	wsBufferSize       = 1024
	incomingBufferSize = 16
)

// MaxSubscriptionIDs caps how many aggregates one subscription may name
const MaxSubscriptionIDs = 1000

var (
	ErrMissingSubscriptionID = errors.New("missing sub_id")
	ErrTooManyAggregateIDs   = errors.New("too many aggregate ids")
	ErrTokenExpired          = errors.New("token expired")
)

var (
	upgrader = websocket.Upgrader{
		ReadBufferSize:  wsBufferSize,
		WriteBufferSize: wsBufferSize,
		// Browsers that send a token subprotocol need one the server selects
		Subprotocols: []string{api.WebSocketProtocol},
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
	}
)

// HandleWebSocket upgrades an HTTP connection to WebSocket and starts streaming events based on
// client subscriptions
func HandleWebSocket(req *WebSocketRequest) {
	conn, err := upgrader.Upgrade(req.Writer, req.Request, nil)
	if err != nil {
		slog.Error("WebSocket upgrade failed", log.Error(err))
		return
	}

	client := &Client{
		hub:           req.Hub,
		conn:          conn,
		getState:      req.State,
		subscriptions: map[string]*clientSubscription{},
		done:          make(chan struct{}),
	}
	if p, ok := auth.PrincipalFrom(req.Request.Context()); ok {
		client.expires = p.Expires
	}

	if req.Register != nil {
		req.Register(client)
	}

	go client.run()
}

func (s *Server) handleWebSocket(c *gin.Context) {
	HandleWebSocket(&WebSocketRequest{
		Hub:     s.eventHub,
		Writer:  c.Writer,
		Request: c.Request,
		State:   s.lookupSubscriptionState,
		Register: func(c *Client) {
			c.onClose = s.unregisterWebSocket
			s.registerWebSocket(c)
		},
	})
}

func (s *Server) lookupSubscriptionState(id timebox.AggregateID) (any, int64, error) {
	switch {
	case events.IsCatalogEventID(id):
		return s.engine.GetCatalogStateSeq()
	case events.IsClusterEventID(id):
		return s.engine.GetClusterStateSeq()
	case events.IsFlowEventID(id):
		return s.engine.GetFlowStateSeq(api.FlowID(id.Key))
	case events.IsFeedEventID(id):
		return s.engine.GetFeedStateSeq(id)
	}
	return nil, 0, nil
}

func (c *Client) run() {
	defer func() {
		c.Close()
		if c.onClose != nil {
			c.onClose(c)
		}
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(scheduler.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(scheduler.Now().Add(pongWait))
		return nil
	})

	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	incoming := make(chan []byte, incomingBufferSize)
	go c.readMessages(incoming)

	// A connection lives no longer than its token, and the client reconnects with a fresh one
	var expired <-chan time.Time
	if !c.expires.IsZero() {
		timer := time.NewTimer(time.Until(c.expires))
		defer timer.Stop()
		expired = timer.C
	}

	for {
		select {
		case <-expired:
			c.sendClose(websocket.ClosePolicyViolation, ErrTokenExpired.Error())
			return

		case message, ok := <-incoming:
			if !ok {
				return
			}
			if !c.handleMessage(message) {
				return
			}

		case <-c.done:
			return

		case <-ticker.C:
			if !c.sendPing() {
				return
			}
		}
	}
}

func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.done)

		c.subMu.Lock()
		for _, sub := range c.subscriptions {
			sub.close()
		}
		c.subscriptions = map[string]*clientSubscription{}
		c.subMu.Unlock()

		if c.conn != nil {
			_ = c.conn.Close()
		}
	})
}

func (c *Client) readMessages(incoming chan []byte) {
	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			close(incoming)
			return
		}
		incoming <- message
	}
}

func (c *Client) handleMessage(message []byte) bool {
	var env clientMessage
	if err := json.Unmarshal(message, &env); err != nil {
		slog.Error("Failed to parse WebSocket message", log.Error(err))
		return true
	}

	switch env.Type {
	case "subscribe":
		var sub api.ClientSubscription
		if err := json.Unmarshal(env.Data, &sub); err != nil {
			slog.Error("Failed to parse subscribe payload", log.Error(err))
			return true
		}
		c.addSubscription(&sub)
	case "unsubscribe":
		var sub api.ClientUnsubscription
		if err := json.Unmarshal(env.Data, &sub); err != nil {
			slog.Error("Failed to parse unsubscribe payload", log.Error(err))
			return true
		}
		c.removeSubscription(sub.SubscriptionID)
		return c.sendUnsubscribeAck(sub.SubscriptionID)
	default:
		return true
	}
	return true
}

func (c *Client) addSubscription(sub *api.ClientSubscription) {
	cs, err := newClientSubscription(c.hub, sub)
	if err != nil {
		slog.Error("Failed to register subscription", log.Error(err))
		return
	}

	c.subMu.Lock()
	if prev := c.subscriptions[cs.id]; prev != nil {
		prev.close()
	}
	c.subscriptions[cs.id] = cs
	c.subMu.Unlock()

	if !c.sendSubscribeState(cs) {
		cs.close()
		c.subMu.Lock()
		delete(c.subscriptions, cs.id)
		c.subMu.Unlock()
		c.Close()
		return
	}

	go c.streamSubscription(cs)
}

func (c *Client) removeSubscription(subscriptionID string) {
	c.subMu.Lock()
	sub := c.subscriptions[subscriptionID]
	delete(c.subscriptions, subscriptionID)
	c.subMu.Unlock()

	if sub != nil {
		sub.close()
	}
}

func (c *Client) streamSubscription(sub *clientSubscription) {
	for ev := range sub.consumer.Receive() {
		if !sub.active.Load() {
			return
		}

		if !c.writeSubscriptionEvent(sub, ev) {
			c.Close()
			return
		}
	}
}

func (c *Client) sendSubscribeState(sub *clientSubscription) bool {
	var items []api.SubscribedItem

	if sub.includeState && c.getState != nil {
		items = make([]api.SubscribedItem, 0, len(sub.aggregateIDs))
		sub.minSeqs = make(map[timebox.AggregateID]int64, len(sub.aggregateIDs))
		for _, id := range sub.aggregateIDs {
			state, nextSeq, err := c.getState(id)
			if err != nil {
				if errors.Is(err, api.ErrFlowNotFound) {
					continue
				}
				slog.Error("Failed to get state for subscription",
					slog.Any("aggregate_id", id),
					log.Error(err))
				return false
			}

			data, err := json.Marshal(state)
			if err != nil {
				slog.Error("Failed to marshal state", slog.Any("aggregate_id", id), log.Error(err))
				return false
			}

			items = append(items, api.SubscribedItem{
				AggregateID: idToStrings(id),
				Data:        data,
				Sequence:    nextSeq,
			})
			sub.minSeqs[id] = nextSeq
		}
	}

	msg := api.SubscribedResult{
		Type:           "subscribed",
		SubscriptionID: sub.id,
		Items:          items,
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(scheduler.Now().Add(writeWait))
	err := c.conn.WriteJSON(msg)
	if err != nil {
		slog.Error("WebSocket write failed", slog.String("context", "subscribed"), log.Error(err))
		return false
	}
	return true
}

func (c *Client) writeSubscriptionEvent(sub *clientSubscription, event *timebox.Event) bool {
	if !sub.active.Load() {
		return true
	}

	if minSeq, ok := sub.minSeqs[event.AggregateID]; ok &&
		event.Sequence < minSeq {
		return true
	}

	wsEvent := transformEvent(event)
	wsEvent.SubscriptionID = sub.id

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(scheduler.Now().Add(writeWait))
	err := c.conn.WriteJSON(wsEvent)
	if err != nil {
		slog.Error("WebSocket write failed", log.Error(err))
		return false
	}
	return true
}

func (c *Client) sendUnsubscribeAck(subscriptionID string) bool {
	msg := api.UnsubscribedResult{
		Type:           "unsubscribed",
		SubscriptionID: subscriptionID,
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(scheduler.Now().Add(writeWait))
	err := c.conn.WriteJSON(msg)
	if err != nil {
		slog.Error("WebSocket write failed", slog.String("context", "unsubscribed"), log.Error(err))
		return false
	}
	return true
}

func (c *Client) sendClose(code int, reason string) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	msg := websocket.FormatCloseMessage(code, reason)
	_ = c.conn.WriteControl(websocket.CloseMessage, msg, scheduler.Now().Add(writeWait))
}

func (c *Client) sendPing() bool {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(scheduler.Now().Add(writeWait))
	err := c.conn.WriteMessage(websocket.PingMessage, nil)
	return err == nil
}

func (s *clientSubscription) close() {
	s.active.Store(false)
	s.consumer.Close()
}

func newClientSubscription(
	hub *event.Hub, sub *api.ClientSubscription,
) (*clientSubscription, error) {
	if sub.SubscriptionID == "" {
		return nil, ErrMissingSubscriptionID
	}
	if len(sub.AggregateIDs) > MaxSubscriptionIDs {
		return nil, ErrTooManyAggregateIDs
	}
	ids, err := stringsToIDs(sub.AggregateIDs)
	if err != nil {
		return nil, err
	}
	res := &clientSubscription{
		id:           sub.SubscriptionID,
		aggregateIDs: ids,
		includeState: sub.IncludeState,
		eventTypes:   subscriptionEventTypes(sub),
	}
	res.consumer = hub.NewAggregatesConsumer(res.aggregateIDs, res.eventTypes...)
	res.active.Store(true)
	return res, nil
}

func stringsToIDs(parts [][]string) ([]timebox.AggregateID, error) {
	res := make([]timebox.AggregateID, 0, len(parts))
	for _, p := range parts {
		id, ok := stringsToID(p)
		if !ok {
			return nil, timebox.ErrInvalidAggregateID
		}
		res = append(res, id)
	}
	return res, nil
}

// stringsToID reads wire form: one part names a type's only aggregate and two name one of many
func stringsToID(parts []string) (timebox.AggregateID, bool) {
	switch len(parts) {
	case 1:
		if parts[0] == events.CatalogPrefix ||
			parts[0] == events.ClusterPrefix {
			return timebox.NewAggregateType(timebox.ID(parts[0])), true
		}
	case 2:
		if parts[0] == events.FlowPrefix {
			return events.FlowKey(parts[1]), parts[1] != ""
		}
		return timebox.NewAggregateID(
			timebox.ID(parts[0]), timebox.ID(parts[1]),
		), parts[0] != "" && parts[1] != ""
	}
	return timebox.AggregateID{}, false
}

func subscriptionEventTypes(sub *api.ClientSubscription) []timebox.EventType {
	if len(sub.EventTypes) == 0 {
		return nil
	}
	eventTypes := make([]timebox.EventType, len(sub.EventTypes))
	for i, eventType := range sub.EventTypes {
		eventTypes[i] = timebox.EventType(eventType)
	}
	return eventTypes
}

func idToStrings(id timebox.AggregateID) []string {
	return []string{string(id.Type), string(id.Key)}
}

func transformEvent(ev *timebox.Event) *api.WebSocketEvent {
	return &api.WebSocketEvent{
		Type:        api.EventType(ev.Type),
		Data:        ev.Data,
		Timestamp:   ev.Timestamp.UnixMilli(),
		AggregateID: idToStrings(ev.AggregateID),
		Sequence:    ev.Sequence,
	}
}
