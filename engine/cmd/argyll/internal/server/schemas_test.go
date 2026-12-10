package server_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/pkg/api"
)

func TestSchemaAPI(t *testing.T) {
	withTestServerEnv(t, func(env *testServerEnv) {
		router := env.Server.SetupRoutes()
		do := func(method, path string, body any) int {
			w := spaceRequest(t, spaceRequestArgs{
				handler: router,
				method:  method,
				path:    path,
				body:    body,
			})
			return w.Code
		}
		path := "/engine/schemas/urn:acme:billing/count"
		integer := map[string]any{"schema": map[string]any{"type": "integer"}}
		count := map[string]any{
			"name":   "urn:acme:billing/count",
			"schema": map[string]any{"type": "integer"},
		}

		assert.Equal(t, http.StatusNotFound, do(http.MethodPut, path, integer))
		assert.Equal(t, http.StatusCreated, do(http.MethodPost, "/engine/schemas", count))
		assert.Equal(t, http.StatusCreated, do(http.MethodPost, "/engine/schemas", count))
		clash := map[string]any{
			"name":   "urn:acme:billing/count",
			"schema": map[string]any{"type": "number"},
		}
		assert.Equal(t, http.StatusConflict, do(http.MethodPost, "/engine/schemas", clash))
		assert.Equal(t, http.StatusOK, do(http.MethodPut, path, integer))
		assert.Equal(t,
			http.StatusOK, do(http.MethodGet, "/engine/schemas/urn:acme:billing%2Fcount", nil))

		w := spaceRequest(t, spaceRequestArgs{
			handler: router,
			method:  http.MethodGet,
			path:    path,
		})
		assert.Equal(t, http.StatusOK, w.Code)
		var got api.Schema
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.Equal(t, api.Name("urn:acme:billing/count"), got.Name)
		assert.JSONEq(t, `{"type":"integer"}`, string(got.Schema))

		w = spaceRequest(t, spaceRequestArgs{
			handler: router,
			method:  http.MethodGet,
			path:    "/engine/schemas",
		})
		assert.Equal(t, http.StatusOK, w.Code)
		var listed api.SchemasListResponse
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &listed))
		assert.Equal(t, 1, listed.Count)

		mismatch := map[string]any{"name": "other", "schema": map[string]any{}}
		assert.Equal(t, http.StatusBadRequest, do(http.MethodPut, path, mismatch))
		bad := map[string]any{"schema": map[string]any{"type": 5}}
		assert.Equal(t, http.StatusBadRequest, do(http.MethodPut, path, bad))
		null := json.RawMessage("null")
		assert.Equal(t, http.StatusBadRequest, do(http.MethodPut, path, null))
		assert.Equal(t, http.StatusBadRequest, do(http.MethodPost, "/engine/schemas", null))

		label := helpers.NewSimpleStep("label")
		label.Attributes["label"] = &api.AttributeSpec{
			Role:  api.RoleConst,
			Const: &api.ConstConfig{Value: `"three"`},
		}
		assert.NoError(t, env.Engine.RegisterStep(label))
		typedLabel := map[string]any{
			"name":   "label",
			"schema": map[string]any{"type": "integer"},
		}
		assert.Equal(t, http.StatusConflict, do(http.MethodPost, "/engine/schemas", typedLabel))

		assert.Equal(t, http.StatusOK, do(http.MethodDelete, path, nil))
		assert.Equal(t, http.StatusNotFound, do(http.MethodDelete, path, nil))
		assert.Equal(t, http.StatusNotFound, do(http.MethodGet, path, nil))

		special := map[string]any{
			"name":   "/a+b/%2F/",
			"schema": map[string]any{"type": "integer"},
		}
		assert.Equal(t, http.StatusCreated, do(http.MethodPost, "/engine/schemas", special))
		assert.Equal(t, http.StatusOK, do(http.MethodGet, "/engine/schemas//a+b/%252F/", nil))
	})
}
