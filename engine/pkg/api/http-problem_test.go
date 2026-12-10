package api_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

const problemBodyLimit = 4 * 1024 // 4 KB

func TestReadHTTPProblem(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		detail string
	}{
		{
			name:   "problem JSON",
			body:   `{"title":"Rejected","detail":"invalid token","status":500}`,
			detail: "invalid token",
		},
		{
			name:   "text",
			body:   "  upstream unavailable\n",
			detail: "upstream unavailable",
		},
		{
			name:   "native JSON",
			body:   `{"error":{"message":"bad model"}}`,
			detail: `{"error":{"message":"bad model"}}`,
		},
		{
			name: "empty",
		},
		{
			name:   "bounded",
			body:   strings.Repeat("x", problemBodyLimit+1),
			detail: strings.Repeat("x", problemBodyLimit),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := &http.Response{
				StatusCode: http.StatusUnauthorized,
				Body:       io.NopCloser(strings.NewReader(tc.body)),
				Request: httptest.NewRequest(
					http.MethodGet, "https://user:secret@host/path?key=secret", nil,
				),
			}
			p := api.ReadHTTPProblem(res)
			assert.Equal(t, http.StatusUnauthorized, p.Status)
			assert.Equal(t, tc.detail, p.Detail)
			assert.Equal(t, "https://host/path", p.Instance)
			assert.NotEmpty(t, p.Error())
		})
	}
}

func TestReadHTTPProblemFailure(t *testing.T) {
	p := api.ReadHTTPProblem(&http.Response{
		StatusCode: http.StatusBadGateway,
		Body:       io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF)),
	})
	assert.Equal(t, http.StatusBadGateway, p.Status)
	assert.Contains(t, p.Detail, io.ErrUnexpectedEOF.Error())
}

func TestWriteProblem(t *testing.T) {
	errs := api.ProblemErrors{
		{Detail: "p value should be at most 1, got 2", Pointer: "/attributes/p/const/value"},
		{Detail: "q value should have at least 3 characters, got 1"},
	}
	err := fmt.Errorf("%w: %w", api.ErrInvalidStep, errs)
	assert.Equal(t, "invalid step: p value should be at most 1, got 2. "+
		"q value should have at least 3 characters, got 1", err.Error())

	w := httptest.NewRecorder()
	api.WriteProblem(w, api.NewTypedProblem(api.ProblemInvalid, err))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, api.ProblemJSONContentType, w.Header().Get("Content-Type"))

	var p api.ProblemDetails
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &p))
	assert.Equal(t, api.ProblemDetails{
		Type:   api.ProblemInvalid,
		Title:  "Invalid request",
		Detail: err.Error(),
		Errors: errs,
		Status: http.StatusBadRequest,
	}, p)
}
