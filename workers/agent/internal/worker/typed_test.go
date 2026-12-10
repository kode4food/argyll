package worker_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/workers/agent/internal/worker"
)

func TestTypedTools(t *testing.T) {
	p := &scriptedProvider{finish: []string{
		`{"detail": "{\"seats\": 40}", "tags": "[\"sales\"]", "score": 80}`,
	}}
	cfg := &worker.Config{
		Capabilities: map[worker.ModelKey]worker.Capabilities{
			{Provider: "test", Model: "test"}: {TypedTools: true},
		},
	}
	tags := `{"type": ["null", "array"], "items": {"type": "string"}}`
	out := attempt(t, cfg, p, &api.AgentRequest{
		Step: agentStep(1, "detail", "tags", "score"),
		Schemas: api.Schemas{
			"score": {Name: "score", Schema: json.RawMessage(`{"type": "integer"}`)},
			"tags":  {Name: "tags", Schema: json.RawMessage(tags)},
		},
	})
	assert.Equal(t, api.Args{
		"detail": map[string]any{"seats": float64(40)},
		"tags":   []any{"sales"},
		"score":  float64(80),
	}, out.Outputs)
	assert.Contains(t, p.toolsJSON(t), "A JSON-encoded value")
}
