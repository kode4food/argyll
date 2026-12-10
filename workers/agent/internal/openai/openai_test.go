package openai_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/workers/agent/internal/openai"
	"github.com/argyll-systems/argyll/workers/agent/internal/worker"
)

func TestChatCompletionsRequestsJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		var body map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, false, body["stream"])
		w.Header().Set("Content-Type", api.JSONContentType)
		_, _ = io.WriteString(w, `{"choices":[{"index":0,"finish_reason":"stop",`+
			`"message":{"role":"assistant","content":"done"}}]}`)
	}))
	defer srv.Close()
	t.Setenv("PROVIDER_URLS", "local="+srv.URL)
	t.Setenv("LOCAL_API_KEY", "test")
	t.Setenv("MODEL_CAPABILITIES", "")
	_, p, err := openai.LoadConfig()
	if !assert.NoError(t, err) {
		return
	}
	c, err := p.Open(&worker.Chat{
		Config: &api.AgentConfig{Provider: "local", Model: "system"},
	})
	if !assert.NoError(t, err) {
		return
	}
	_, err = c.Turn(t.Context())
	assert.NoError(t, err)
}
