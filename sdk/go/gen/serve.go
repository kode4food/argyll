package gen

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/util"
	argyll "github.com/argyll-systems/argyll/sdk/go"
)

// StepDef is a generated step: its specification, the Schemas of its outputs, and the handlers
// serving it
type StepDef struct {
	Invoke     http.HandlerFunc
	Compensate http.HandlerFunc
	Step       *api.Step
	Schemas    []*api.Schema
}

// DefaultTimeout is the engine client timeout used while registering
const DefaultTimeout = 30 * time.Second

// Serve registers the given steps with the engine and serves their handlers. The Argyll URL,
// hostname and port come from ARGYLL_URL, STEP_HOSTNAME and STEP_PORT environment variables
func Serve(ctx context.Context, steps ...StepDef) error {
	addr := argyll.LocalStepAddr()
	argyllURL := argyll.EnvOr(argyll.EnvLookup{
		Name:    "ARGYLL_URL",
		Default: argyll.DefaultURL,
	})

	client := argyll.NewClient(argyllURL, DefaultTimeout)
	if err := Register(ctx, client, addr.BaseURL, steps...); err != nil {
		return err
	}

	slog.Info("Step server starting", slog.String("endpoint", addr.BaseURL))
	server := &http.Server{
		Addr:    ":" + addr.Port,
		Handler: Mux(steps...),
	}
	return server.ListenAndServe()
}

// Register registers the given steps and the Schemas of their outputs with the engine, pointing the
// steps at the handlers served under the base URL
func Register(ctx context.Context, client *argyll.Client, base string, steps ...StepDef) error {
	for _, s := range steps {
		for _, sch := range s.Schemas {
			if err := client.RegisterSchema(ctx, sch); err != nil {
				return err
			}
		}
		if err := registerStep(ctx, client, base, s); err != nil {
			return err
		}
	}
	return nil
}

// Mux returns a handler serving the steps and a health endpoint
func Mux(steps ...StepDef) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", argyll.HealthHandler(""))
	for _, s := range steps {
		mux.HandleFunc("/"+string(s.Step.ID), s.Invoke)
		if s.Compensate != nil {
			mux.HandleFunc("/"+string(s.Step.ID)+"/compensate", s.Compensate)
		}
	}
	return mux
}

// the generator writes endpoints as paths, this adds the serving host
func registerStep(ctx context.Context, client *argyll.Client, base string, s StepDef) error {
	st := s.Step.Copy()
	st.HTTP = util.MutableCopy(s.Step.HTTP)
	st.HTTP.Invoke.Endpoint = base + st.HTTP.Invoke.Endpoint
	st.HTTP.Health = base + st.HTTP.Health
	if st.HTTP.Compensate != nil {
		st.HTTP.Compensate = util.MutableCopy(st.HTTP.Compensate)
		st.HTTP.Compensate.Endpoint = base + st.HTTP.Compensate.Endpoint
	}
	return client.RegisterStep(ctx, st)
}
