package openapi_test

import (
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/mcp/openapi"
)

const nodesSpec = `
openapi: 3.0.3
info: {title: Nodes, version: "1"}
paths:
  /nodes/{id}:
    get:
      operationId: getNode
      parameters:
        - name: id
          in: path
          required: true
          schema: {type: integer, minimum: 1}
      responses:
        "200":
          description: found
          content:
            application/json:
              schema: {$ref: "#/components/schemas/Node"}
components:
  schemas:
    Node:
      type: object
      properties:
        label: {type: string, nullable: true, maxLength: 20, example: root}
        parent: {$ref: "#/components/schemas/Node"}
        weight: {type: number, minimum: 0, exclusiveMinimum: true}
        tags:
          type: array
          minItems: 1
          items: {type: string}
        address:
          type: object
          additionalProperties: false
          properties:
            city: {type: string}
`

func TestJSONSchema(t *testing.T) {
	res, err := openapi.AnalyzeContract(openapi.Args{SpecText: catalogSpec}, nil, nil)
	if !assert.NoError(t, err) {
		return
	}
	ops := map[api.StepID]openapi.Operation{}
	for _, op := range res.Operations {
		ops[op.ID] = op
	}

	// Each value carries a JSON Schema ready to register for its Attribute
	inventory := ops["create-inventory"]
	assert.Nil(t, inventory.Inputs[0].JSONSchema)
	assert.Equal(t, map[string]any{
		"type":     "object",
		"required": []any{"carrier"},
		"properties": map[string]any{
			"carrier": map[string]any{"type": "string", "enum": []any{"ups", "dhl"}},
		},
	}, inventory.Inputs[1].JSONSchema)
	assert.Equal(t,
		map[string]any{"type": "string", "enum": []any{"open", "closed"}},
		ops["get-address"].Outputs[1].JSONSchema)
	assert.Equal(t, map[string]any{
		"type":  "array",
		"items": map[string]any{"type": "object"},
	}, ops["search-companies"].Outputs[0].JSONSchema)
}

func TestJSONSchemaConversion(t *testing.T) {
	res, err := openapi.AnalyzeContract(openapi.Args{SpecText: nodesSpec}, nil, nil)
	if !assert.NoError(t, err) || !assert.Len(t, res.Operations, 1) {
		return
	}
	op := res.Operations[0]
	assert.Equal(t,
		map[string]any{"type": "integer", "minimum": float64(1)}, op.Inputs[0].JSONSchema)

	// Nullable becomes a null type, and OpenAPI-only keywords drop out
	outputs := map[api.Name]openapi.Arg{}
	for _, arg := range op.Outputs {
		outputs[arg.Name] = arg
	}
	assert.Equal(t, map[string]any{
		"type":      []any{"string", "null"},
		"maxLength": float64(20),
	}, outputs["label"].JSONSchema)
	assert.Equal(t, map[string]any{
		"type":             "number",
		"exclusiveMinimum": float64(0),
	}, outputs["weight"].JSONSchema)

	// A recursive component stays a reference into $defs
	parent := outputs["parent"].JSONSchema
	props, _ := parent["properties"].(map[string]any)
	assert.Equal(t, map[string]any{"$ref": "#/$defs/Node"}, props["parent"])
	defs, _ := parent["$defs"].(map[string]any)
	node, _ := defs["Node"].(map[string]any)
	nodeProps, _ := node["properties"].(map[string]any)
	assert.Equal(t, map[string]any{"$ref": "#/$defs/Node"}, nodeProps["parent"])

	// Nonempty arrays and closed objects keep their constraints
	assert.Equal(t, map[string]any{
		"type":     "array",
		"minItems": float64(1),
		"items":    map[string]any{"type": "string"},
	}, outputs["tags"].JSONSchema)
	assert.Equal(t, map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties":           map[string]any{"city": map[string]any{"type": "string"}},
	}, outputs["address"].JSONSchema)

	// Each document compiles on its own as JSON Schema 2020-12
	for name, arg := range outputs {
		c := jsonschema.NewCompiler()
		c.DefaultDraft(jsonschema.Draft2020)
		assert.NoError(t, c.AddResource("urn:"+string(name), arg.JSONSchema))
		_, err := c.Compile("urn:" + string(name))
		assert.NoError(t, err)
	}
}
