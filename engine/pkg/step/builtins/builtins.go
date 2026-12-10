// Package builtins provides Argyll's standard step implementations
package builtins

import (
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/step"
)

type (
	// Client invokes HTTP-backed steps
	Client interface {
		Invoke(*api.Step, api.Args, api.Metadata) (api.Args, error)
		Compensate(*api.Step, api.Args, api.Metadata) error
	}

	// CallbackURL returns the callback endpoint for asynchronous HTTP work
	CallbackURL func(
		fs api.FlowStep, tkn api.Token, action api.CallbackAction, secret string,
	) string
)

// BaseCallbackURL constructs callback URLs below a fixed base URL
func BaseCallbackURL(base string) CallbackURL {
	return func(
		fs api.FlowStep, token api.Token, action api.CallbackAction, secret string,
	) string {
		return base + api.CallbackPath(fs, token, action, secret)
	}
}

// All returns all standard handlers using the supplied HTTP client
func All(client Client, callback CallbackURL) step.Handlers {
	return step.Handlers{
		api.StepTypeScript:  Script(),
		api.StepTypeService: HTTP(client, callback),
		api.StepTypeFlow:    Flow(),
	}
}
