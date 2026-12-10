package mcp_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/mcp"
)

func TestDiffProposedStepsTool(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripperFunc(
			func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/engine/steps" || r.Method != http.MethodGet {
					return jsonResponse(
						http.StatusNotFound, []byte(`{"error":"not found"}`),
					), nil
				}
				return jsonResponse(http.StatusOK, []byte(`{
					"steps": [
						{
							"id": "same-step",
							"name": "Same Step",
							"type": "service",
							"attributes": {
								"customer_id": {
									"role": "required"
								},
								"order_id": {
									"role": "output"
								}
							}
						},
						{
							"id": "update-step",
							"name": "Update Step",
							"type": "service",
							"attributes": {
								"customer_id": {
									"role": "required"
								},
								"status": { "role": "output" }
							}
						}
					],
					"count": 2
				}`)), nil
			},
		),
	}
	c := newClient(t, mcp.NewServer("http://example", hc))
	text := callToolText(t, c, "diff_proposed_steps", map[string]any{
		"steps": []map[string]any{
			{
				"id":   "same-step",
				"name": "Same Step",
				"type": "service",
				"attributes": map[string]any{
					"customer_id": map[string]any{"role": "required"},
					"order_id":    map[string]any{"role": "output"},
				},
			},
			{
				"id":   "update-step",
				"name": "Update Step",
				"type": "service",
				"attributes": map[string]any{
					"customer_id": map[string]any{"role": "required"},
					"order_id":    map[string]any{"role": "output"},
				},
			},
			{
				"id":   "new-step",
				"name": "New Step",
				"type": "service",
				"attributes": map[string]any{
					"customer_id": map[string]any{"role": "required"},
					"order_id":    map[string]any{"role": "output"},
				},
			},
		},
	})

	var payload map[string]any
	err := json.Unmarshal([]byte(text), &payload)
	assert.NoError(t, err)

	summary := payload["summary"].(map[string]any)
	assert.Equal(t, float64(1), summary["create"])
	assert.Equal(t, float64(1), summary["update"])
	assert.Equal(t, float64(1), summary["skip"])

	items := payload["steps"].([]any)
	assert.Len(t, items, 3)
}

func TestDiffProposedStepsDetectsTagsAndAgent(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripperFunc(
			func(*http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, []byte(`{
					"steps": [{
						"id": "assess",
						"name": "Assess",
						"description": "old",
						"type": "agent",
						"tags": ["team:core"],
						"agent": {"provider": "anthropic", "model": "a"},
						"attributes": {}
					}],
					"count": 1
				}`)), nil
			},
		),
	}
	c := newClient(t, mcp.NewServer("http://example", hc))
	text := callToolText(t, c, "diff_proposed_steps", map[string]any{
		"steps": []map[string]any{{
			"id":          "assess",
			"name":        "Assess",
			"description": "new",
			"type":        "agent",
			"tags":        []string{"team:risk"},
			"agent":       map[string]any{"provider": "anthropic", "model": "b"},
			"attributes":  map[string]any{},
		}},
	})

	var payload map[string]any
	assert.NoError(t, json.Unmarshal([]byte(text), &payload))
	summary := payload["summary"].(map[string]any)
	assert.Equal(t, float64(1), summary["update"])
	assert.Contains(t, text, `"tags"`)
	assert.Contains(t, text, `"agent"`)
	assert.Contains(t, text, `"description"`)
}

func TestApplyProposedStepsTool(t *testing.T) {
	var posts []map[string]any
	var puts []map[string]any

	hc := &http.Client{
		Transport: roundTripperFunc(
			func(r *http.Request) (*http.Response, error) {
				switch {
				case r.URL.Path == "/engine/steps" &&
					r.Method == http.MethodGet:
					return jsonResponse(http.StatusOK, []byte(`{
						"steps": [
							{
								"id": "same-step",
								"name": "Same Step",
								"type": "service",
								"attributes": {
									"customer_id": {
										"role": "required"
									},
									"order_id": {
										"role": "output"
									}
								}
							},
							{
								"id": "update-step",
								"name": "Update Step",
								"type": "service",
								"attributes": {
									"customer_id": {
										"role": "required"
									},
									"status": {
										"role": "output"
									}
								}
							}
						],
						"count": 2
					}`)), nil
				case r.URL.Path == "/engine/steps" &&
					r.Method == http.MethodPost:
					var body map[string]any
					data, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					err = json.Unmarshal(data, &body)
					assert.NoError(t, err)
					posts = append(posts, body)
					return jsonResponse(
						http.StatusCreated, []byte(`{"message":"created"}`),
					), nil
				case r.URL.Path == "/engine/steps/update-step" &&
					r.Method == http.MethodPut:
					var body map[string]any
					data, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					err = json.Unmarshal(data, &body)
					assert.NoError(t, err)
					puts = append(puts, body)
					return jsonResponse(
						http.StatusOK, []byte(`{"message":"updated"}`),
					), nil
				default:
					return jsonResponse(
						http.StatusNotFound, []byte(`{"error":"not found"}`),
					), nil
				}
			},
		),
	}

	c := newClient(t, mcp.NewServer("http://example", hc))
	text := callToolText(t, c, "apply_proposed_steps", map[string]any{
		"steps": []map[string]any{
			{
				"id":   "same-step",
				"name": "Same Step",
				"type": "service",
				"attributes": map[string]any{
					"customer_id": map[string]any{"role": "required"},
					"order_id":    map[string]any{"role": "output"},
				},
			},
			{
				"id":   "update-step",
				"name": "Update Step",
				"type": "service",
				"attributes": map[string]any{
					"customer_id": map[string]any{"role": "required"},
					"order_id":    map[string]any{"role": "output"},
				},
			},
			{
				"id":   "new-step",
				"name": "New Step",
				"type": "service",
				"attributes": map[string]any{
					"customer_id": map[string]any{"role": "required"},
					"order_id":    map[string]any{"role": "output"},
				},
			},
		},
	})

	var payload map[string]any
	err := json.Unmarshal([]byte(text), &payload)
	assert.NoError(t, err)
	assert.Len(t, posts, 1)
	assert.Len(t, puts, 1)

	summary := payload["summary"].(map[string]any)
	assert.Equal(t, float64(2), summary["applied"])
	assert.Equal(t, float64(1), summary["skipped"])
}

func TestApplyProposedStepsVerifiesSemanticReadback(t *testing.T) {
	gets := 0
	hc := &http.Client{
		Transport: roundTripperFunc(
			func(r *http.Request) (*http.Response, error) {
				switch {
				case r.URL.Path == "/engine/steps" &&
					r.Method == http.MethodGet:
					gets++
					if gets == 1 {
						return jsonResponse(
							http.StatusOK, []byte(`{"steps":[],"count":0}`),
						), nil
					}
					return jsonResponse(http.StatusOK, []byte(`{
						"steps": [
							{
								"id": "send-sms",
								"name": "Send SMS",
								"type": "service",
								"attributes": {
									"body": {
										"role": "required"
									}
								}
							}
						],
						"count": 1
					}`)), nil
				case r.URL.Path == "/engine/steps" &&
					r.Method == http.MethodPost:
					return jsonResponse(
						http.StatusCreated, []byte(`{"message":"created"}`),
					), nil
				default:
					return jsonResponse(
						http.StatusNotFound, []byte(`{"error":"not found"}`),
					), nil
				}
			},
		),
	}

	c := newClient(t, mcp.NewServer("http://example", hc))
	text := callToolText(t, c, "apply_proposed_steps", map[string]any{
		"steps": []map[string]any{
			{
				"id":   "send-sms",
				"name": "Send SMS",
				"type": "service",
				"attributes": map[string]any{
					"body": map[string]any{
						"role": "required",
						"required": map[string]any{
							"mapping": map[string]any{"name": "message_text"},
						},
					},
					"took": map[string]any{
						"role": "metric",
						"metric": map[string]any{
							"selector": map[string]any{
								"language": "argyll",
								"source":   "elapsed",
							},
						},
					},
				},
			},
		},
	})

	var payload map[string]any
	err := json.Unmarshal([]byte(text), &payload)
	assert.NoError(t, err)

	summary := payload["summary"].(map[string]any)
	assert.Equal(t, "failed", summary["verification_status"])
	assert.Equal(t, float64(2), summary["verification_issues"])

	verification := payload["verification"].(map[string]any)
	var paths []any
	for _, raw := range verification["issues"].([]any) {
		issue := raw.(map[string]any)
		assert.Equal(t, "send-sms", issue["step_id"])
		paths = append(paths, issue["path"])
	}
	assert.ElementsMatch(t, []any{
		"attributes.body.required.mapping",
		"attributes.took.metric.selector",
	}, paths)
}

func TestApplyProposedStepsEngineEdges(t *testing.T) {
	semantic := map[string]any{
		"id":   "send",
		"name": "Send",
		"attributes": map[string]any{
			"body": map[string]any{
				"role":   "output",
				"output": map[string]any{"mapping": map[string]any{"name": "text"}},
			},
		},
	}
	existing := `{"steps":[{"id":"send","name":"Old"}]}`

	for _, tc := range []struct {
		name        string
		gets        []string
		write       int
		skipUpdates bool
		fails       bool
		check       func(*testing.T, map[string]any)
	}{
		{
			name:  "rejects a registry that is not an object",
			gets:  []string{`[]`},
			fails: true,
		},
		{
			name:  "reports a failed create",
			gets:  []string{`{"steps":[]}`},
			write: http.StatusInternalServerError,
			fails: true,
		},
		{
			name:  "reports a failed update",
			gets:  []string{existing},
			write: http.StatusInternalServerError,
			fails: true,
		},
		{
			name:  "reports a failed readback",
			gets:  []string{`{"steps":[]}`, ``},
			write: http.StatusCreated,
			fails: true,
		},
		{
			name:  "flags a step missing from readback",
			gets:  []string{`{"steps":[]}`, `{"steps":["junk",{"name":"no id"}]}`},
			write: http.StatusCreated,
			check: func(t *testing.T, payload map[string]any) {
				verification := payload["verification"].(map[string]any)
				assert.Equal(t, "failed", verification["status"])
				issue := verification["issues"].([]any)[0].(map[string]any)
				assert.Equal(t, "missing_step", issue["kind"])
			},
		},
		{
			name:        "skips updates when requested",
			gets:        []string{existing},
			skipUpdates: true,
			check: func(t *testing.T, payload map[string]any) {
				skipped := payload["skipped_steps"].([]any)[0].(map[string]any)
				assert.Equal(t, "updates disabled for this apply call", skipped["reason"])
				assert.Equal(t, "skipped", payload["verification"].(map[string]any)["status"])
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gets := 0
			hc := &http.Client{
				Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
					if r.Method != http.MethodGet {
						return jsonResponse(tc.write, []byte(`{}`)), nil
					}
					body := tc.gets[gets]
					gets++
					if body == "" {
						return jsonResponse(http.StatusInternalServerError, []byte(`{}`)), nil
					}
					return jsonResponse(http.StatusOK, []byte(body)), nil
				}),
			}
			c := newClient(t, mcp.NewServer("http://example", hc))
			args := map[string]any{
				"steps": []map[string]any{semantic},
			}
			if tc.skipUpdates {
				args["skip_updates"] = true
			}
			if tc.fails {
				assert.True(t, callToolFails(t, c, "apply_proposed_steps", args))
				return
			}
			var payload map[string]any
			text := callToolText(t, c, "apply_proposed_steps", args)
			assert.NoError(t, json.Unmarshal([]byte(text), &payload))
			tc.check(t, payload)
		})
	}
}

func TestProposedStepsTools(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, []byte(`{"steps":[]}`)), nil
		}),
	}
	c := newClient(t, mcp.NewServer("http://example", hc))
	for _, tool := range []string{"diff_proposed_steps", "apply_proposed_steps"} {
		assert.True(t, callToolFails(t, c, tool, map[string]any{}))
		for _, steps := range [][]map[string]any{
			{{"name": "no id"}, {"id": "a"}},
			{{"id": " "}},
			{{"id": "a"}, {"id": "a"}},
		} {
			assert.True(t, callToolFails(t, c, tool, map[string]any{"steps": steps}))
		}
	}

	text := callToolText(t, c, "diff_proposed_steps", map[string]any{
		"steps": []map[string]any{{"id": "b"}, {"id": "a"}},
	})
	var payload struct {
		Steps []struct {
			ID string `json:"id"`
		} `json:"steps"`
	}
	assert.NoError(t, json.Unmarshal([]byte(text), &payload))
	assert.Len(t, payload.Steps, 2)
	assert.Equal(t, "a", payload.Steps[0].ID)
}
