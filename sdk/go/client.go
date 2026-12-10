package argyll

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

type (
	// Client provides functionality for interacting with the orchestrator API, including step
	// registration, flow management, and state queries
	Client struct {
		httpClient *http.Client
		baseURL    string
		token      string
	}

	// FlowClient provides access to a specific flow
	FlowClient struct {
		*Client
		flowID api.FlowID
	}

	httpRequest struct {
		Method    string
		URL       string
		Body      any
		ErrorType error
		Accepted  []int
		Result    any
	}
)

const (
	DefaultStepPort = 8081

	routeSteps   = "/engine/steps"
	routeFlows   = "/engine/flows"
	routeSchemas = "/engine/schemas"
)

var (
	ErrRegisterStep   = errors.New("failed to register step")
	ErrUpdateStep     = errors.New("failed to update step")
	ErrRegisterSchema = errors.New("failed to register schema")
	ErrUpdateSchema   = errors.New("failed to update schema")
	ErrListSteps      = errors.New("failed to list steps")
	ErrStartFlow      = errors.New("failed to start flow")
	ErrGetFlow        = errors.New("failed to get flow")
	ErrGetFlowStatus  = errors.New("failed to get flow status")
)

// NewClient creates an engine client using service credentials from the environment
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL:    baseURL,
		httpClient: engineHTTPClient(timeout),
	}
}

// WithToken replaces the configured credentials with an explicit bearer token
func (c *Client) WithToken(token string) *Client {
	c.httpClient = &http.Client{
		Timeout:       c.httpClient.Timeout,
		CheckRedirect: c.httpClient.CheckRedirect,
	}
	c.token = token
	return c
}

// ListSteps retrieves all registered steps from the orchestrator
func (c *Client) ListSteps(ctx context.Context) (*api.StepsListResponse, error) {
	var result api.StepsListResponse
	err := c.doHTTPRequest(ctx, httpRequest{
		Method:    "GET",
		URL:       c.url(routeSteps),
		ErrorType: ErrListSteps,
		Accepted:  []int{http.StatusOK},
		Result:    &result,
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Flow returns a client for accessing a specific flow
func (c *Client) Flow(id api.FlowID) *FlowClient {
	return &FlowClient{
		Client: c,
		flowID: id,
	}
}

// GetState retrieves the current state of the flow
func (c *FlowClient) GetState(ctx context.Context) (api.FlowState, error) {
	var result api.FlowState
	err := c.doHTTPRequest(ctx, httpRequest{
		Method:    "GET",
		URL:       c.url("%s/%s", routeFlows, c.flowID),
		ErrorType: ErrGetFlow,
		Accepted:  []int{http.StatusOK},
		Result:    &result,
	})
	if err != nil {
		return api.FlowState{}, err
	}
	return result, nil
}

// GetStatus retrieves the current status of the flow
func (c *FlowClient) GetStatus(ctx context.Context) (*api.FlowStatusResponse, error) {
	var result api.FlowStatusResponse
	err := c.doHTTPRequest(ctx, httpRequest{
		Method:    "GET",
		URL:       c.url("%s/%s/status", routeFlows, c.flowID),
		ErrorType: ErrGetFlowStatus,
		Accepted:  []int{http.StatusOK},
		Result:    &result,
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// FlowID returns the flow ID for this client
func (c *FlowClient) FlowID() api.FlowID {
	return c.flowID
}

// RegisterStep registers a step, updating an existing registration on conflict and retrying
// transient failures
func (c *Client) RegisterStep(ctx context.Context, st *api.Step) error {
	return retryRegistration(ctx, ErrStepRegistration, func() error {
		err := c.createStep(ctx, st)
		if isConflict(err) {
			err = c.updateStep(ctx, st)
		}
		return err
	})
}

// RegisterSchema registers the Schema of an Attribute name, retrying transient failures. An equal
// Schema already registered succeeds, and a different one returns the conflict at once
func (c *Client) RegisterSchema(ctx context.Context, sch *api.Schema) error {
	return retryRegistration(ctx, ErrSchemaRegistration, func() error {
		return c.createSchema(ctx, sch)
	})
}

// UpdateSchema replaces the registered Schema of an Attribute name, retrying transient failures
func (c *Client) UpdateSchema(ctx context.Context, sch *api.Schema) error {
	return retryRegistration(ctx, ErrSchemaRegistration, func() error {
		return c.updateSchema(ctx, sch)
	})
}

func (c *Client) createSchema(ctx context.Context, sch *api.Schema) error {
	if err := sch.Validate(); err != nil {
		return err
	}
	return c.doHTTPRequest(ctx, httpRequest{
		Method:    "POST",
		URL:       c.url(routeSchemas),
		Body:      sch,
		ErrorType: ErrRegisterSchema,
		Accepted:  []int{http.StatusOK, http.StatusCreated},
	})
}

func (c *Client) updateSchema(ctx context.Context, sch *api.Schema) error {
	if err := sch.Validate(); err != nil {
		return err
	}
	return c.doHTTPRequest(ctx, httpRequest{
		Method:    "PUT",
		URL:       c.url("%s/%s", routeSchemas, url.PathEscape(string(sch.Name))),
		Body:      sch,
		ErrorType: ErrUpdateSchema,
		Accepted:  []int{http.StatusOK},
	})
}

func (c *Client) updateStep(ctx context.Context, st *api.Step) error {
	if err := st.Validate(); err != nil {
		return err
	}
	return c.doHTTPRequest(ctx, httpRequest{
		Method:    "PUT",
		URL:       c.url("%s/%s", routeSteps, st.ID),
		Body:      st,
		ErrorType: ErrUpdateStep,
		Accepted:  []int{http.StatusOK},
	})
}

func (c *Client) url(format string, args ...any) string {
	path := fmt.Sprintf(format, args...)
	return c.baseURL + path
}

func (c *Client) createStep(ctx context.Context, st *api.Step) error {
	if err := st.Validate(); err != nil {
		return err
	}
	return c.doHTTPRequest(ctx, httpRequest{
		Method:    "POST",
		URL:       c.url(routeSteps),
		Body:      st,
		ErrorType: ErrRegisterStep,
		Accepted:  []int{http.StatusOK, http.StatusCreated},
	})
}

func (c *Client) startFlow(ctx context.Context, req *api.CreateFlowRequest) error {
	return c.doHTTPRequest(ctx, httpRequest{
		Method:    "POST",
		URL:       c.url(routeFlows),
		Body:      req,
		ErrorType: ErrStartFlow,
		Accepted:  []int{http.StatusOK, http.StatusCreated},
	})
}

func (c *Client) doHTTPRequest(ctx context.Context, req httpRequest) error {
	var body io.Reader
	if req.Body != nil {
		bodyBytes, err := json.Marshal(req.Body)
		if err != nil {
			return err
		}
		body = bytes.NewReader(bodyBytes)
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return err
	}

	if req.Body != nil {
		httpReq.Header.Set("Content-Type", api.JSONContentType)
	}
	if c.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	for _, status := range req.Accepted {
		if resp.StatusCode == status {
			if req.Result != nil {
				return json.NewDecoder(resp.Body).Decode(req.Result)
			}
			return nil
		}
	}

	respBody, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("%w: status %d, body: %s", req.ErrorType, resp.StatusCode, string(respBody))
}

// retryRegistration retries until register succeeds, returning a conflict as it arrives
func retryRegistration(ctx context.Context, failure error, register func() error) error {
	for attempt := 1; attempt <= MaxRegistrationAttempts; attempt++ {
		err := register()
		if err == nil || isConflict(err) {
			return err
		}
		if attempt >= MaxRegistrationAttempts {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * BackoffMultiplier):
		}
	}
	return fmt.Errorf("%w: %d attempts", failure, MaxRegistrationAttempts)
}

func isConflict(err error) bool {
	return err != nil && strings.Contains(err.Error(), "status 409")
}
