package argyll_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	argyll "github.com/argyll-systems/argyll/sdk/go"
)

func TestNewAsyncContext(t *testing.T) {
	meta := api.Metadata{
		api.MetaFlowID:     "test-flow",
		api.MetaStepID:     "test-step",
		api.MetaWebhookURL: "http://localhost:8080/callbacks/test-flow/test-step/t123",
	}

	ctx := argyll.NewStepContext(t.Context(), "test-flow", "test-step", meta)

	ac, err := argyll.NewAsyncContext(ctx)
	assert.NoError(t, err)
	assert.Equal(t, "test-flow", ac.FlowID())
	assert.Equal(t, "test-step", ac.StepID())
	assert.Equal(t, "http://localhost:8080/callbacks/test-flow/test-step/t123", ac.WebhookURL())
}

func TestAsyncContextMissingMeta(t *testing.T) {
	tests := []struct {
		name    string
		meta    api.Metadata
		wantErr error
	}{
		{
			name:    "no metadata",
			meta:    nil,
			wantErr: argyll.ErrMetadataNotFound,
		},
		{
			name:    "missing webhook_url",
			meta:    api.Metadata{},
			wantErr: argyll.ErrWebhookURLNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := argyll.NewStepContext(t.Context(), "test-flow", "test-step", tt.meta)
			_, err := argyll.NewAsyncContext(ctx)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestAsyncContextComplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "POST", r.Method)

			var outputs api.Args
			err := json.NewDecoder(r.Body).Decode(&outputs)
			assert.NoError(t, err)
			assert.Equal(t, "result-value", outputs["output_key"])

			w.WriteHeader(http.StatusOK)
		},
	))
	defer server.Close()

	meta := api.Metadata{
		api.MetaFlowID:     "test-flow",
		api.MetaStepID:     "test-step",
		api.MetaWebhookURL: server.URL,
	}

	ctx := argyll.NewStepContext(t.Context(), "test-flow", "test-step", meta)
	ac, err := argyll.NewAsyncContext(ctx)
	assert.NoError(t, err)

	err = ac.Success(api.Args{"output_key": "result-value"})
	assert.NoError(t, err)
}

func TestAsyncContextFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, api.ProblemJSONContentType, r.Header.Get("Content-Type"))
			var problem api.ProblemDetails
			err := json.NewDecoder(r.Body).Decode(&problem)
			assert.NoError(t, err)
			assert.Contains(t, problem.Detail, "general error")

			w.WriteHeader(http.StatusOK)
		},
	))
	defer server.Close()

	meta := api.Metadata{
		api.MetaFlowID:     "test-flow",
		api.MetaStepID:     "test-step",
		api.MetaWebhookURL: server.URL,
	}

	ctx := argyll.NewStepContext(t.Context(), "test-flow", "test-step", meta)
	ac, err := argyll.NewAsyncContext(ctx)
	assert.NoError(t, err)

	err = ac.Fail(assert.AnError)
	assert.NoError(t, err)
}

func TestAsyncContextWebhookError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal error"))
		},
	))
	defer server.Close()

	meta := api.Metadata{
		api.MetaFlowID:     "test-flow",
		api.MetaStepID:     "test-step",
		api.MetaWebhookURL: server.URL,
	}

	ctx := argyll.NewStepContext(t.Context(), "test-flow", "test-step", meta)
	ac, err := argyll.NewAsyncContext(ctx)
	assert.NoError(t, err)

	err = ac.Success(api.Args{"key": "value"})
	assert.ErrorIs(t, err, argyll.ErrWebhookError)
	assert.Contains(t, err.Error(), "500")
	assert.Contains(t, err.Error(), "internal error")
}

func TestAsyncContextWebhookRetry(t *testing.T) {
	tests := []struct {
		name      string
		failures  int32
		status    int
		wantCalls int32
		wantErr   bool
	}{
		{
			name:      "retries unavailable until delivered",
			failures:  2,
			status:    http.StatusServiceUnavailable,
			wantCalls: 3,
		},
		{
			name:      "gives up after bounded retries",
			failures:  10,
			status:    http.StatusServiceUnavailable,
			wantCalls: 4,
			wantErr:   true,
		},
		{
			name:      "does not retry other errors",
			failures:  10,
			status:    http.StatusInternalServerError,
			wantCalls: 1,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					var outputs api.Args
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&outputs))
					assert.Equal(t, api.Args{"key": "value"}, outputs)
					if calls.Add(1) <= tt.failures {
						w.WriteHeader(tt.status)
						return
					}
					w.WriteHeader(http.StatusOK)
				},
			))
			defer server.Close()

			meta := api.Metadata{api.MetaWebhookURL: server.URL}
			ctx := argyll.NewStepContext(t.Context(), "test-flow", "test-step", meta)
			ac, err := argyll.NewAsyncContext(ctx)
			assert.NoError(t, err)

			err = ac.Success(api.Args{"key": "value"})
			if tt.wantErr {
				assert.ErrorIs(t, err, argyll.ErrWebhookError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantCalls, calls.Load())
		})
	}
}

func TestComplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "POST", r.Method)

			var outputs api.Args
			err := json.NewDecoder(r.Body).Decode(&outputs)
			assert.NoError(t, err)
			assert.Equal(t, "value1", outputs["key1"])
			assert.Equal(t, "value2", outputs["key2"])

			w.WriteHeader(http.StatusOK)
		},
	))
	defer server.Close()

	meta := api.Metadata{
		api.MetaFlowID:     "test-flow",
		api.MetaStepID:     "test-step",
		api.MetaWebhookURL: server.URL,
	}

	ctx := argyll.NewStepContext(t.Context(), "test-flow", "test-step", meta)
	ac, err := argyll.NewAsyncContext(ctx)
	assert.NoError(t, err)

	err = ac.Complete(api.Args{
		"key1": "value1",
		"key2": "value2",
	})
	assert.NoError(t, err)
}
