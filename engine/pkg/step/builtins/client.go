package builtins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/argyll-systems/argyll/engine"
	"github.com/argyll-systems/argyll/engine/internal/engine/scheduler"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/log"
	"github.com/argyll-systems/argyll/engine/pkg/util"
)

// httpClient invokes step handlers over HTTP
type httpClient struct {
	httpClient *http.Client
	timeout    time.Duration
}

var _ Client = (*httpClient)(nil)

var (
	ErrHTTPError          = errors.New("step returned HTTP error")
	ErrNoHTTPConfig       = errors.New("step has no HTTP configuration")
	ErrMissingEndpointArg = errors.New("missing endpoint argument")
	ErrInvalidOutputJSON  = errors.New("invalid output JSON")
)

var endpointParamPattern = regexp.MustCompile(`\{([^{}]+)\}`)

var retryableHTTPStatuses = util.SetOf(http.StatusRequestTimeout, http.StatusTooManyRequests)

// NewHTTPClient creates a new HTTP client with the specified request timeout
func NewHTTPClient(timeout time.Duration) Client {
	return &httpClient{
		httpClient: &http.Client{
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				callback := via[0].Header.Get(api.HeaderWebhookURL) != ""
				if callback || len(via) >= api.MaxHTTPRedirects {
					return api.SameOriginRedirect(r, via)
				}
				return nil
			},
		},
		timeout: timeout,
	}
}

// Invoke sends an HTTP POST request to the step's endpoint with the provided arguments and
// metadata, returning the step's output arguments or an error
func (c *httpClient) Invoke(st *api.Step, args api.Args, meta api.Metadata) (api.Args, error) {
	if st.HTTP == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoHTTPConfig, st.ID)
	}

	respBody, err := c.sendAction(sendActionArgs{
		step:    st,
		action:  &st.HTTP.Invoke,
		name:    "invoke",
		args:    args,
		meta:    meta,
		timeout: st.HTTP.Invoke.Timeout,
	})
	if err != nil {
		return nil, err
	}

	return parseResponse(st, respBody)
}

// Compensate sends selected work attributes to the compensate endpoint
func (c *httpClient) Compensate(st *api.Step, args api.Args, meta api.Metadata) error {
	if st.HTTP == nil || st.HTTP.Compensate == nil {
		return fmt.Errorf("%w: %s", ErrNoHTTPConfig, st.ID)
	}

	_, err := c.sendAction(sendActionArgs{
		step:    st,
		action:  st.HTTP.Compensate,
		name:    "compensate",
		args:    args,
		meta:    meta,
		timeout: st.HTTP.CompensateTimeout(),
	})
	return err
}

func (c *httpClient) sendRequest(
	st *api.Step, timeout time.Duration, httpReq *http.Request,
) ([]byte, error) {
	ctx, cancel := context.WithTimeout(httpReq.Context(), timeout)
	defer cancel()

	req := httpReq.Clone(ctx)

	start := scheduler.Now()
	resp, err := c.httpClient.Do(req)
	dur := time.Since(start)

	if err != nil {
		slog.Error("HTTP request failed",
			log.StepID(st.ID),
			slog.Int("duration_ms", int(dur.Milliseconds())),
			log.Error(err))
		return nil, errors.Join(api.ErrWorkNotCompleted, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		slog.Error("Failed to read response body", log.StepID(st.ID), log.Error(err))
		return nil, errors.Join(api.ErrWorkNotCompleted, err)
	}

	if resp.StatusCode/100 != 2 { // not a 2xx success response
		return nil, httpError(resp.StatusCode, resp.Header.Get("Content-Type"), respBody)
	}

	return respBody, nil
}

func (c *httpClient) requestTimeout(timeoutMS int64) time.Duration {
	if timeoutMS > 0 {
		return time.Duration(timeoutMS) * time.Millisecond
	}
	return c.timeout
}

// sendActionArgs describes one HTTP action call
type sendActionArgs struct {
	step    *api.Step
	action  *api.HTTPAction
	name    string
	args    api.Args
	meta    api.Metadata
	timeout int64
}

func (c *httpClient) sendAction(a sendActionArgs) ([]byte, error) {
	endpoint, err := resolveEndpoint(a.action.Endpoint, a.args)
	if err != nil {
		slog.Error("Failed to resolve endpoint",
			log.StepID(a.step.ID),
			slog.String("action", a.name),
			log.Error(err))
		return nil, err
	}

	method := a.action.DefaultedMethod()
	var body io.Reader
	if method != "GET" && method != "DELETE" {
		data, err := json.Marshal(a.args)
		if err != nil {
			slog.Error("Failed to marshal request",
				log.StepID(a.step.ID),
				slog.String("action", a.name),
				log.Error(err))
			return nil, err
		}
		body = bytes.NewBuffer(data)
	}

	httpReq, err := http.NewRequest(method, endpoint, body)
	if err != nil {
		slog.Error("Failed to create request",
			log.StepID(a.step.ID),
			slog.String("action", a.name),
			log.Error(err))
		return nil, err
	}
	setRequestHeaders(httpReq, a.meta)

	return c.sendRequest(a.step, c.requestTimeout(a.timeout), httpReq)
}

// postJSON posts a JSON body to url with the Argyll metadata headers, under the default timeout
func (c *httpClient) postJSON(st *api.Step, url string, v any, meta api.Metadata) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	setRequestHeaders(httpReq, meta)
	_, err = c.sendRequest(st, c.timeout, httpReq)
	return err
}

func setRequestHeaders(httpReq *http.Request, meta api.Metadata) {
	httpReq.Header.Set("Accept", api.JSONContentType)
	httpReq.Header.Set("User-Agent", engine.UserAgent)
	api.SetMetadataHeaders(httpReq.Header, meta)
	if httpReq.Body != nil {
		httpReq.Header.Set("Content-Type", api.JSONContentType)
	}
}

func resolveEndpoint(endpoint string, args api.Args) (string, error) {
	matches := endpointParamPattern.FindAllStringSubmatchIndex(endpoint, -1)
	if len(matches) == 0 {
		return endpoint, nil
	}

	var buf bytes.Buffer
	last := 0
	for _, match := range matches {
		if len(match) < 4 {
			continue
		}
		start := match[0]
		end := match[1]
		nameStart := match[2]
		nameEnd := match[3]
		name := api.Name(endpoint[nameStart:nameEnd])
		value, ok := args[name]
		if !ok {
			return "", fmt.Errorf("%w: %s", ErrMissingEndpointArg, name)
		}
		buf.WriteString(endpoint[last:start])
		buf.WriteString(url.PathEscape(endpointValue(value)))
		last = end
	}
	buf.WriteString(endpoint[last:])
	return buf.String(), nil
}

func endpointValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	}

	data, err := json.Marshal(value)
	if err == nil {
		return string(data)
	}

	return fmt.Sprint(value)
}

func parseResponse(st *api.Step, respBody []byte) (api.Args, error) {
	if len(bytes.TrimSpace(respBody)) == 0 {
		return nil, nil
	}

	var outputs api.Args
	if err := json.Unmarshal(respBody, &outputs); err != nil {
		slog.Error("Failed to unmarshal response", log.StepID(st.ID), log.Error(err))
		return nil, fmt.Errorf("%w: %w", ErrInvalidOutputJSON, err)
	}

	return outputs, nil
}

func httpError(status int, contentType string, body []byte) error {
	problem := problemFromBody(contentType, body)
	err := httpStatusError(status, problem)
	if retryableHTTPStatus(status) {
		return errors.Join(api.ErrWorkNotCompleted, err)
	}
	return err
}

func httpStatusError(status int, problem *api.ProblemDetails) error {
	if problem != nil && problem.Error() != "" {
		return fmt.Errorf("%w: status %d: %s", ErrHTTPError, status, problem)
	}
	return fmt.Errorf("%w: status %d", ErrHTTPError, status)
}

func retryableHTTPStatus(status int) bool {
	return status >= http.StatusInternalServerError || retryableHTTPStatuses.Contains(status)
}

func problemFromBody(contentType string, body []byte) *api.ProblemDetails {
	if !api.IsProblemJSON(contentType) {
		return nil
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var problem api.ProblemDetails
	if err := json.Unmarshal(body, &problem); err != nil {
		return nil
	}
	if problem.Type == "" && problem.Title == "" && problem.Detail == "" {
		return nil
	}
	return &problem
}
