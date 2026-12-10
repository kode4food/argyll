package guidance_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/mcp/internal/guidance"
)

const goalsSchema = "engine-api.json#/components/schemas/%s/properties/goals"

func TestRead(t *testing.T) {
	text, err := guidance.Read("openapi-ingestion.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "required.match") {
		t.Fatalf("expected OpenAPI guidance to mention required.match")
	}
}

func TestRenderTemplate(t *testing.T) {
	code, err := guidance.RenderTemplate("go-step.tmpl", struct {
		StepName         api.Name
		Method           string
		ScriptLanguage   string
		ScriptBody       string
		Inputs           []api.Name
		Outputs          []api.Name
		IsAsync          bool
		IsExternal       bool
		IsScript         bool
		HasNonPostMethod bool
	}{
		StepName: "example-step",
		Method:   "POST",
		Inputs:   []api.Name{"customer_id"},
		Outputs:  []api.Name{"email"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(code, "example-step") {
		t.Fatalf("expected rendered template to include step name")
	}
}

func TestEngineAPIGoalsSchema(t *testing.T) {
	raw, err := guidance.Read("engine-api.yaml")
	if !assert.NoError(t, err) {
		return
	}
	doc, err := openapi3.NewLoader().LoadFromData([]byte(raw))
	if !assert.NoError(t, err) {
		return
	}
	b, err := json.Marshal(doc)
	if !assert.NoError(t, err) {
		return
	}
	c := jsonschema.NewCompiler()
	err = c.AddResource("engine-api.json", decode(t, string(b)))
	if !assert.NoError(t, err) {
		return
	}

	for _, name := range []string{
		"CreateFlowRequest", "ExecutionPlanRequest", "ExecutionPlan",
		"FlowConfig",
	} {
		t.Run(name, func(t *testing.T) {
			goals, err := c.Compile(fmt.Sprintf(goalsSchema, name))
			if !assert.NoError(t, err) {
				return
			}

			assert.NoError(t, goals.Validate(decode(t,
				`{"steps":["a","b"],"else":{"steps":["c"]}}`,
			)))
			for _, bad := range []string{
				`{}`, `{"steps":[]}`, `{"steps":["a"],"else":{"steps":[]}}`,
				`{"steps":["a"],"else":{}}`, `["a"]`, `[["a"]]`,
			} {
				assert.Error(t, goals.Validate(decode(t, bad)))
			}
		})
	}
}

func decode(t *testing.T, raw string) any {
	t.Helper()
	var res any
	assert.NoError(t, json.Unmarshal([]byte(raw), &res))
	return res
}
