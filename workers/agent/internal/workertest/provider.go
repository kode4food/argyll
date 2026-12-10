package workertest

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/step/builtins"
	"github.com/argyll-systems/argyll/workers/agent/internal/worker"
)

const otherProvider api.ProviderID = "other"

func (s *suite) testDefaultProvider(t *testing.T) {
	p := s.h.New(&worker.Config{})
	assert.Equal(t, []api.ProviderID{s.h.Provider}, p.Names())
	assert.True(t, p.Supports(s.h.Provider))
	assert.False(t, p.Supports(otherProvider))
}

// testEmptyReply counts the usage of a reply that holds neither text nor tool calls
func (s *suite) testEmptyReply(t *testing.T) {
	usage := Usage{
		Input:  replyInput,
		Output: replyOutput,
	}
	if s.h.ReportsCost {
		usage.Cost = new(0.125)
	}
	model := &fakeModel{responses: []string{s.h.Empty(usage)}}
	modelSrv := httptest.NewServer(model)
	defer modelSrv.Close()

	req := s.request()
	req.Step.Agent.MaxTurns = 1
	out := s.invoke(t, s.config(modelSrv.URL), req)
	assert.NotNil(t, out.body.Problem)
	assert.Equal(t, float64(replyInput), out.body.Usage["input_tokens"])
	assert.Equal(t, float64(replyOutput), out.body.Usage["output_tokens"])
	if s.h.ReportsCost {
		assert.Equal(t, 0.125, out.body.Usage["cost"])
	}

	// The adapter reports the empty reply as its own error, still carrying the usage
	model = &fakeModel{responses: []string{s.h.Empty(usage)}}
	directSrv := httptest.NewServer(model)
	defer directSrv.Close()
	p := s.h.New(s.config(directSrv.URL))
	conv, err := p.Open(&worker.Chat{
		Config: req.Step.Agent,
		System: "System",
		User:   "Input",
	})
	if !assert.NoError(t, err) {
		return
	}
	turn, err := conv.Turn(t.Context())
	if s.h.EmptyErr != nil {
		assert.ErrorIs(t, err, s.h.EmptyErr)
	} else {
		assert.NoError(t, err)
		assert.Empty(t, turn.Calls)
	}
	assert.Equal(t, int64(replyInput), turn.InputTokens)
	assert.Equal(t, int64(replyOutput), turn.OutputTokens)
	if s.h.ReportsCost {
		assert.Equal(t, usage.Cost, turn.Cost)
	}
}

// testUnsupportedEffort fails an effort the model lists nowhere, before asking the model
func (s *suite) testUnsupportedEffort(t *testing.T) {
	if !s.h.RejectsEffort {
		t.Skip("the provider's API judges effort itself")
	}
	model := &fakeModel{}
	modelSrv := httptest.NewServer(model)
	defer modelSrv.Close()

	req := s.request()
	req.Step.Agent.Effort = "unsupported"
	out := s.invoke(t, s.config(modelSrv.URL), req)
	if assert.NotNil(t, out.body.Problem) {
		assert.Equal(t, http.StatusUnprocessableEntity, out.body.Problem.Status)
	}
	assert.Nil(t, model.request(0))
}

// testCapabilityOverride lists models as the configured capabilities describe them: hidden
// models are left out and configured efforts replace the provider's
func (s *suite) testCapabilityOverride(t *testing.T) {
	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", api.JSONContentType)
		_, _ = io.WriteString(w, s.h.ModelList)
	}))
	defer models.Close()

	// The harness sets the provider's own capabilities, so the overrides join them afterward
	cfg := s.config(models.URL)
	p := s.h.New(cfg)
	caps := maps.Clone(cfg.Capabilities)
	if caps == nil {
		caps = map[worker.ModelKey]worker.Capabilities{}
	}
	want := make([]api.AgentModel, 0, len(s.h.Models))
	for i, m := range s.h.Models {
		key := worker.ModelKey{
			Provider: s.h.Provider,
			Model:    m.ID,
		}
		switch {
		case i == 0:
			caps[key] = worker.Capabilities{Efforts: []api.Effort{"xhigh"}}
			m.Efforts = []api.Effort{"xhigh"}
		case i == len(s.h.Models)-1:
			caps[key] = worker.Capabilities{Hidden: true}
			continue
		}
		want = append(want, m)
	}
	cfg.Capabilities = caps

	req := httptest.NewRequest(http.MethodGet, builtins.AgentCapabilitiesPath, nil)
	resp := httptest.NewRecorder()
	worker.New(cfg, p).Handler().ServeHTTP(resp, req)
	var list api.AgentCapabilities
	assert.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
	if assert.Len(t, list.Providers, 1) {
		assert.Equal(t, want, list.Providers[0].Models)
	}
}
