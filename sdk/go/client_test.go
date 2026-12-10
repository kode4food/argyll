package argyll_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	argyll "github.com/argyll-systems/argyll/sdk/go"
)

func TestNewClient(t *testing.T) {
	timeout := 30 * time.Second
	client := argyll.NewClient("http://localhost:8080", timeout)

	assert.NotNil(t, client)
}

func TestClientSendsToken(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			seen = append(seen, r.Header.Get("Authorization"))
			_ = json.NewEncoder(w).Encode(api.StepsListResponse{})
		},
	))
	defer server.Close()

	t.Setenv(argyll.TokenURLEnv, "")
	explicit := argyll.NewClient(server.URL, time.Second).WithToken("explicit")
	_, err := explicit.ListSteps(context.Background())
	assert.NoError(t, err)

	_, err = argyll.NewClient(server.URL, time.Second).ListSteps(context.Background())
	assert.NoError(t, err)

	assert.Equal(t, []string{"Bearer explicit", ""}, seen)
}

func TestRegisterStepSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "POST", r.Method)
			assert.Equal(t, "/engine/steps", r.URL.Path)
			assert.Equal(t, api.JSONContentType, r.Header.Get("Content-Type"))

			var st api.Step
			err := json.NewDecoder(r.Body).Decode(&st)
			assert.NoError(t, err)

			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"message": "registered",
			})
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)

	err := client.NewStep().
		WithName("Test Step").
		WithEndpoint("http://test").
		Register(context.Background())

	assert.NoError(t, err)
}

func TestRegisterCreated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)

	err := client.NewStep().
		WithName("Test").
		WithEndpoint("http://test").
		Register(context.Background())

	assert.NoError(t, err)
}

func TestRegisterStepError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal error"))
			cancel()
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)

	err := client.NewStep().WithName("Test").WithEndpoint("http://test").Register(ctx)

	assert.Error(t, err)
}

func TestRegisterSchemaCreated(t *testing.T) {
	var got api.Schema
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "POST", r.Method)
			assert.Equal(t, "/engine/schemas", r.URL.Path)
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
			w.WriteHeader(http.StatusCreated)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	err := client.RegisterSchema(context.Background(), &api.Schema{
		Name:   "count",
		Schema: json.RawMessage(`{"type":"integer"}`),
	})

	assert.NoError(t, err)
	assert.Equal(t, api.Name("count"), got.Name)
	assert.JSONEq(t, `{"type":"integer"}`, string(got.Schema))
}

func TestRegisterSchemaConflict(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			calls++
			w.WriteHeader(http.StatusConflict)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	err := client.RegisterSchema(context.Background(), &api.Schema{
		Name:   "count",
		Schema: json.RawMessage(`{"type":"integer"}`),
	})

	assert.ErrorIs(t, err, argyll.ErrRegisterSchema)
	assert.Equal(t, 1, calls)
}

func TestUpdateSchema(t *testing.T) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, r.Method+" "+r.URL.EscapedPath())
			w.WriteHeader(http.StatusOK)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	err := client.UpdateSchema(context.Background(), &api.Schema{
		Name:   "urn:acme/count",
		Schema: json.RawMessage(`{"type":"integer"}`),
	})

	assert.NoError(t, err)
	assert.Equal(t, []string{"PUT /engine/schemas/urn:acme%2Fcount"}, calls)
}

func TestRegisterSchemaError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			cancel()
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	err := client.RegisterSchema(ctx, &api.Schema{
		Name:   "count",
		Schema: json.RawMessage(`{"type":"integer"}`),
	})

	assert.ErrorIs(t, err, context.Canceled)
}

func TestStartSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "POST", r.Method)
			assert.Equal(t, "/engine/flows", r.URL.Path)

			var req api.CreateFlowRequest
			err := json.NewDecoder(r.Body).Decode(&req)
			assert.NoError(t, err)

			w.WriteHeader(http.StatusOK)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	ctx := context.Background()
	err := client.NewFlow("wf-1").
		WithGoals(api.Goals{Steps: []api.StepID{"goal-step"}}).
		WithInitialState(api.InitArgs{"input": {"value"}}).
		Start(ctx)
	assert.NoError(t, err)
}

func TestStartError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("bad request"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	err := client.NewFlow("wf-1").
		WithGoals(api.Goals{Steps: []api.StepID{"goal-step"}}).
		Start(context.Background())
	assert.Error(t, err)
}

func TestListStepsSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			assert.Equal(t, "/engine/steps", r.URL.Path)

			response := api.StepsListResponse{
				Steps: []*api.Step{
					{ID: "step1", Name: "Step 1"},
					{ID: "step2", Name: "Step 2"},
				},
				Count: 2,
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(response)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	result, err := client.ListSteps(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 2, result.Count)
	assert.Len(t, result.Steps, 2)
}

func TestListStepsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("unauthorized"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	_, err := client.ListSteps(context.Background())
	assert.Error(t, err)
}

func TestContextCancellation(t *testing.T) {
	serverDone := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-serverDone:
			}
			w.WriteHeader(http.StatusOK)
		},
	))
	defer server.Close()
	defer close(serverDone)

	client := argyll.NewClient(server.URL, 5*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.NewStep().WithName("Test").WithEndpoint("http://test").Register(ctx)

	assert.Error(t, err)
}

func TestFlow(t *testing.T) {
	client := argyll.NewClient("http://localhost:8080", 30*time.Second)
	fc := client.Flow("test-flow-123")
	assert.Equal(t, api.FlowID("test-flow-123"), fc.FlowID())
}

func TestFlowGetState(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			assert.Equal(t, "/engine/flows/my-flow", r.URL.Path)

			fl := api.FlowState{
				ID:     "my-flow",
				Status: api.FlowActive,
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(fl)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("my-flow")

	fl, err := fc.GetState(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, api.FlowID("my-flow"), fl.ID)
	assert.Equal(t, api.FlowActive, fl.Status)
}

func TestFlowGetStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			assert.Equal(t, "/engine/flows/my-flow/status", r.URL.Path)

			resp := api.FlowStatusResponse{
				ID:     "my-flow",
				Status: api.FlowCompleted,
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(resp)
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("my-flow")

	status, err := fc.GetStatus(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, api.FlowID("my-flow"), status.ID)
	assert.Equal(t, api.FlowCompleted, status.Status)
}

func TestGetState404(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("flow not found"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("nonexistent-flow")

	_, err := fc.GetState(context.Background())
	assert.Error(t, err)
}

func TestGetStatus404(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("flow not found"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("nonexistent-flow")

	_, err := fc.GetStatus(context.Background())
	assert.Error(t, err)
}

func TestGetState500(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal server error"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("test-flow")

	_, err := fc.GetState(context.Background())
	assert.Error(t, err)
}

func TestGetStatus500(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal server error"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("test-flow")

	_, err := fc.GetStatus(context.Background())
	assert.Error(t, err)
}

func TestGetStateMalformed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("not valid json{"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("test-flow")

	_, err := fc.GetState(context.Background())
	assert.Error(t, err)
}

func TestGetStatusMalformed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("not valid json{"))
		},
	))
	defer server.Close()

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("test-flow")

	_, err := fc.GetStatus(context.Background())
	assert.Error(t, err)
}

func TestGetStateCancelled(t *testing.T) {
	serverDone := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-serverDone:
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(api.FlowState{})
		},
	))
	defer server.Close()
	defer close(serverDone)

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("test-flow")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := fc.GetState(ctx)
	assert.Error(t, err)
}

func TestGetStatusCancelled(t *testing.T) {
	serverDone := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-serverDone:
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(api.FlowStatusResponse{})
		},
	))
	defer server.Close()
	defer close(serverDone)

	client := argyll.NewClient(server.URL, 5*time.Second)
	fc := client.Flow("test-flow")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := fc.GetStatus(ctx)
	assert.Error(t, err)
}

func TestGetStateNetworkError(t *testing.T) {
	client := argyll.NewClient("http://localhost:1", 1*time.Millisecond)
	fc := client.Flow("test-flow")

	_, err := fc.GetState(context.Background())
	assert.Error(t, err)
}

func TestGetStatusNetworkError(t *testing.T) {
	client := argyll.NewClient("http://localhost:1", 1*time.Millisecond)
	fc := client.Flow("test-flow")

	_, err := fc.GetStatus(context.Background())
	assert.Error(t, err)
}
