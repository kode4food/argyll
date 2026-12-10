package workertest

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/workers/agent/internal/worker"
)

func (s *suite) testSchemas(t *testing.T) {
	model := &fakeModel{responses: []string{
		s.reply(ToolCall{
			ID:        "t1",
			Name:      "finish",
			Arguments: `{"score": "high"}`,
		}),
		s.reply(ToolCall{
			ID:        "t2",
			Name:      "finish",
			Arguments: `{"score": 80}`,
		}),
	}}
	modelSrv := httptest.NewServer(model)
	defer modelSrv.Close()

	req := s.request()
	req.Step.Agent.MaxTurns = 3
	req.Step.Attributes["lead"] = &api.AttributeSpec{
		Role:     api.RoleRequired,
		Required: &api.RequiredConfig{Collect: api.InputCollectAll},
	}
	req.Step.Attributes["tree"] = &api.AttributeSpec{Role: api.RoleOptional}
	req.Inputs = api.Args{"lead": []any{"acme"}}
	req.Schemas = api.Schemas{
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
	}
	out := s.invoke(t, s.config(modelSrv.URL), req)
	assert.Equal(t, api.Args{"score": float64(80)}, out.body.Outputs)

	first := model.request(0)
	tools := mustJSON(t, s.h.Tools(first))
	assert.Contains(t, tools, `integer`)
	system := mustJSON(t, s.h.System(first))
	assert.Contains(t, system, `array`)
	assert.Contains(t, system, `minLength`)
	assert.Contains(t, system, `child`)
	assert.NotContains(t, system, `$ref`)

	// The mistyped score goes back to the model, which corrects it
	assert.Contains(t, mustJSON(t, model.request(1)), "violates its schema")

	t.Run("keywords beside a reference", func(t *testing.T) {
		model := &fakeModel{responses: []string{
			s.reply(ToolCall{
				ID:        "t1",
				Name:      "finish",
				Arguments: `{"score": 5}`,
			}),
			s.reply(ToolCall{
				ID:        "t2",
				Name:      "finish",
				Arguments: `{"score": 12}`,
			}),
		}}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()

		req := s.request()
		req.Step.Agent.MaxTurns = 3
		req.Schemas = api.Schemas{
			"score": {
				Name: "score",
				Schema: json.RawMessage(`{
					"$defs": {"floor": {"type": "integer", "minimum": 10}},
					"$ref": "#/$defs/floor",
					"minimum": 0
				}`),
			},
		}
		out := s.invoke(t, s.config(modelSrv.URL), req)
		assert.Equal(t, api.Args{"score": float64(12)}, out.body.Outputs)
		assert.Contains(t, mustJSON(t, model.request(1)), "violates its schema")
		assert.Contains(t, mustJSON(t, s.h.Tools(model.request(0))), "allOf")
	})

	t.Run("expansion budget", func(t *testing.T) {
		model := &fakeModel{}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()

		// Each level reuses the next from two fields, doubling the inlined tree
		defs := map[string]any{"l20": map[string]any{"type": "string"}}
		for i := range 20 {
			next := map[string]any{"$ref": fmt.Sprintf("#/$defs/l%d", i+1)}
			defs[fmt.Sprintf("l%d", i)] = map[string]any{
				"type":       "object",
				"properties": map[string]any{"a": next, "b": next},
			}
		}
		req := s.request()
		req.Schemas = api.Schemas{
			"score": {
				Name: "score",
				Schema: json.RawMessage(mustJSON(t, map[string]any{
					"$defs": defs,
					"$ref":  "#/$defs/l0",
				})),
			},
		}
		out := s.invoke(t, s.config(modelSrv.URL), req)
		if assert.NotNil(t, out.body.Problem) {
			assert.Equal(t, http.StatusUnprocessableEntity, out.body.Problem.Status)
			assert.Contains(t, out.body.Problem.Detail, "too large")
		}
	})

	t.Run("typed tools", func(t *testing.T) {
		model := &fakeModel{responses: []string{
			s.reply(ToolCall{
				ID:        "t1",
				Name:      "finish",
				Arguments: `{"detail": "{\"seats\": 40}", "tags": "[\"sales\"]", "score": 80}`,
			}),
		}}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()

		// The harness sets the provider's own capabilities, so the flag joins them afterward
		cfg := s.config(modelSrv.URL)
		p := s.h.New(cfg)
		caps := maps.Clone(cfg.Capabilities)
		if caps == nil {
			caps = map[worker.ModelKey]worker.Capabilities{}
		}
		key := worker.ModelKey{
			Provider: s.h.Provider,
			Model:    testModel,
		}
		caps[key] = worker.Capabilities{TypedTools: true}
		cfg.Capabilities = caps
		srv := httptest.NewServer(worker.New(cfg, p).Handler())
		defer srv.Close()

		req := s.request()
		req.Step.Attributes["detail"] = &api.AttributeSpec{Role: api.RoleOutput}
		req.Step.Attributes["tags"] = &api.AttributeSpec{Role: api.RoleOutput}
		tags := `{"type": ["null", "array"], "items": {"type": "string"}}`
		req.Schemas = api.Schemas{
			"score": {Name: "score", Schema: json.RawMessage(`{"type": "integer"}`)},
			"tags":  {Name: "tags", Schema: json.RawMessage(tags)},
		}
		out := invokeWorker(t, srv.URL, req)
		assert.Equal(t, api.Args{
			"detail": map[string]any{"seats": float64(40)},
			"tags":   []any{"sales"},
			"score":  float64(80),
		}, out.body.Outputs)
		tools := mustJSON(t, s.h.Tools(model.request(0)))
		assert.Contains(t, tools, "A JSON-encoded value")
	})
}
