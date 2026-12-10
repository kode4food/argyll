package worker_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/step/builtins"
	"github.com/argyll-systems/argyll/workers/agent/internal/worker"
)

// scriptedProvider answers each turn with the next scripted finish arguments, keeping the Chat it
// opened and the replies the worker sent back
type scriptedProvider struct {
	mu      sync.Mutex
	finish  []string
	chat    *worker.Chat
	replies []string
}

const attemptTimeout = 5 * time.Second

func TestSchemas(t *testing.T) {
	p := &scriptedProvider{finish: []string{`{"score": "high"}`, `{"score": 80}`}}
	st := agentStep(3, "score")
	st.Attributes["lead"] = &api.AttributeSpec{
		Role:     api.RoleRequired,
		Required: &api.RequiredConfig{Collect: api.InputCollectAll},
	}
	st.Attributes["tree"] = &api.AttributeSpec{Role: api.RoleOptional}
	out := attempt(t, &worker.Config{}, p, &api.AgentRequest{
		Step:   st,
		Inputs: api.Args{"lead": []any{"acme"}},
		Schemas: api.Schemas{
			// A reference back into itself widens to any value
			"tree": {
				Name: "tree",
				Schema: json.RawMessage(`{
					"$defs": {"node": {
						"type": "object",
						"properties": {"child": {"$ref": "#/$defs/node"}}
					}},
					"$ref": "#/$defs/node"
				}`),
			},
			"lead": {
				Name: "lead",
				Schema: json.RawMessage(`{
					"$defs": {"name": {"type": "string", "minLength": 1}},
					"$ref": "#/$defs/name"
				}`),
			},
			"score": {
				Name:   "score",
				Schema: json.RawMessage(`{"type": "integer", "minimum": 0}`),
			},
		},
	})
	assert.Equal(t, api.Args{"score": float64(80)}, out.Outputs)

	assert.Contains(t, p.toolsJSON(t), `integer`)
	system := p.system()
	assert.Contains(t, system, `array`)
	assert.Contains(t, system, `minLength`)
	assert.Contains(t, system, `child`)
	assert.NotContains(t, system, `$ref`)

	// The mistyped score goes back to the model, which corrects it
	if assert.Len(t, p.replies, 1) {
		assert.Contains(t, p.replies[0], "violates its schema")
	}
}

func TestSchemaKeywordsBesideRef(t *testing.T) {
	p := &scriptedProvider{finish: []string{`{"score": 5}`, `{"score": 12}`}}
	out := attempt(t, &worker.Config{}, p, &api.AgentRequest{
		Step: agentStep(3, "score"),
		Schemas: api.Schemas{
			"score": {
				Name: "score",
				Schema: json.RawMessage(`{
					"$defs": {"floor": {"type": "integer", "minimum": 10}},
					"$ref": "#/$defs/floor",
					"minimum": 0
				}`),
			},
		},
	})
	assert.Equal(t, api.Args{"score": float64(12)}, out.Outputs)
	if assert.Len(t, p.replies, 1) {
		assert.Contains(t, p.replies[0], "violates its schema")
	}
	assert.Contains(t, p.toolsJSON(t), "allOf")
}

func TestSchemaExpansionBudget(t *testing.T) {
	// Each level reuses the next from two fields, doubling the inlined tree
	defs := map[string]any{"l20": map[string]any{"type": "string"}}
	for i := range 20 {
		next := map[string]any{"$ref": fmt.Sprintf("#/$defs/l%d", i+1)}
		defs[fmt.Sprintf("l%d", i)] = map[string]any{
			"type":       "object",
			"properties": map[string]any{"a": next, "b": next},
		}
	}
	doc, err := json.Marshal(map[string]any{
		"$defs": defs,
		"$ref":  "#/$defs/l0",
	})
	if !assert.NoError(t, err) {
		return
	}
	out := attempt(t, &worker.Config{}, &scriptedProvider{}, &api.AgentRequest{
		Step: agentStep(1, "score"),
		Schemas: api.Schemas{
			"score": {
				Name:   "score",
				Schema: doc,
			},
		},
	})
	if assert.NotNil(t, out.Problem) {
		assert.Equal(t, http.StatusUnprocessableEntity, out.Problem.Status)
		assert.Contains(t, out.Problem.Detail, "too large")
	}
}

func (p *scriptedProvider) Supports(api.ProviderID) bool {
	return true
}

func (p *scriptedProvider) Names() []api.ProviderID {
	return nil
}

func (p *scriptedProvider) Models(context.Context, api.ProviderID) ([]api.AgentModel, error) {
	return nil, nil
}

func (p *scriptedProvider) Open(ch *worker.Chat) (worker.Convo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chat = ch
	return p, nil
}

func (p *scriptedProvider) Turn(context.Context) (worker.Turn, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.finish) == 0 {
		return worker.Turn{}, nil
	}
	args := p.finish[0]
	p.finish = p.finish[1:]
	return worker.Turn{Calls: []worker.ToolCall{{
		ID:   "call",
		Name: "finish",
		Args: json.RawMessage(args),
	}}}, nil
}

func (p *scriptedProvider) Answer(results []worker.ToolResult) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, r := range results {
		p.replies = append(p.replies, r.Content)
	}
}

func (p *scriptedProvider) Nudge(string) {}

func (p *scriptedProvider) system() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.chat.System
}

func (p *scriptedProvider) toolsJSON(t *testing.T) string {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	data, err := json.Marshal(p.chat.Tools)
	assert.NoError(t, err)
	return string(data)
}

func agentStep(maxTurns int, outputs ...api.Name) *api.Step {
	st := &api.Step{
		ID:   "score",
		Type: api.StepTypeAgent,
		Agent: &api.AgentConfig{
			Provider:  "test",
			Model:     "test",
			Prologue:  "# Score",
			MaxTurns:  maxTurns,
			MaxTokens: 100,
		},
		Attributes: api.AttributeSpecs{},
	}
	for _, name := range outputs {
		st.Attributes[name] = &api.AttributeSpec{Role: api.RoleOutput}
	}
	return st
}

// attempt runs one attempt through the worker's HTTP contract and returns the reported outcome
func attempt(
	t *testing.T, cfg *worker.Config, p worker.Provider, req *api.AgentRequest,
) api.AgentOutcome {
	t.Helper()
	outcomes := make(chan api.AgentOutcome, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var out api.AgentOutcome
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&out))
		outcomes <- out
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	req.Timeout = attemptTimeout.Milliseconds()
	body, err := json.Marshal(req)
	if !assert.NoError(t, err) {
		return api.AgentOutcome{}
	}
	invoke := httptest.NewRequest(
		http.MethodPost, builtins.AgentInvokePath, strings.NewReader(string(body)),
	)
	invoke.Header.Set(api.HeaderWebhookURL, hook.URL)
	rec := httptest.NewRecorder()
	worker.New(cfg, p).Handler().ServeHTTP(rec, invoke)
	assert.Equal(t, http.StatusAccepted, rec.Code)
	select {
	case out := <-outcomes:
		return out
	case <-time.After(attemptTimeout):
		assert.Fail(t, "no outcome reported")
		return api.AgentOutcome{}
	}
}
