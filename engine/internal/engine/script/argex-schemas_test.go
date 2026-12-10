package script_test

import (
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/internal/engine/script"
	"github.com/argyll-systems/argyll/engine/pkg/api"
)

const (
	orderSchema = `{
		"$defs": {
			"item": {
				"type": "object",
				"properties": {"sku": {"type": "string"}},
				"required": ["sku"],
				"additionalProperties": false
			}
		},
		"type": "object",
		"properties": {
			"total": {"type": "number"},
			"note": {"type": "string"},
			"items": {"type": "array", "items": {"$ref": "#/$defs/item"}},
			"tags": {
				"type": "array",
				"prefixItems": [{"type": "string"}],
				"items": {"type": "number"}
			},
			"meta": {"type": "object", "additionalProperties": {"type": "string"}},
			"codes": {"type": "object", "patternProperties": {"^c": {"type": "string"}}},
			"choice": {"oneOf": [{"type": "string"}, {"type": "number"}]}
		},
		"required": ["total", "items"],
		"additionalProperties": false
	}`

	treeSchema = `{
		"$defs": {
			"node": {
				"type": "object",
				"properties": {
					"value": {"type": "number"},
					"children": {"type": "array", "items": {"$ref": "#/$defs/node"}}
				},
				"required": ["value"],
				"additionalProperties": false
			}
		},
		"$ref": "#/$defs/node"
	}`

	loopSchema = `{
		"$defs": {"a": {"$ref": "#/$defs/b"}, "b": {"$ref": "#/$defs/a"}},
		"$ref": "#/$defs/a"
	}`

	testSchemaURL = "urn:test:schema"
)

var testSchemas = map[api.Name]string{
	"order":      orderSchema,
	"tree":       treeSchema,
	"loop":       loopSchema,
	"count":      `{"type":"integer"}`,
	"acme.count": `{"type":"integer"}`,
	"result":     `{"type":"integer"}`,
}

func TestArgExSchemasAccept(t *testing.T) {
	for name, st := range map[string]*api.Step{
		"field read": typedPredicateStep(
			"order", requiredAttr(), `order.total > 1`,
		),
		"optional field read": typedPredicateStep(
			"order", requiredAttr(), `order.note == "x"`,
		),
		"read through this": typedPredicateStep(
			"order", requiredAttr(), `this.order.total > 1`,
		),
		"element field read": typedPredicateStep(
			"order", requiredAttr(), `order.items | any i: i.sku == "a"`,
		),
		"open object field": typedPredicateStep(
			"order", requiredAttr(), `order.meta.x == "x"`,
		),
		"pattern object field": typedPredicateStep(
			"order", requiredAttr(), `order.codes.x == "x"`,
		),
		"prefixed array read": typedPredicateStep(
			"order", requiredAttr(), `order.tags[0] == 1`,
		),
		"union field read": typedPredicateStep(
			"order", requiredAttr(), `order.choice.x == 1`,
		),
		"recursive read": typedPredicateStep(
			"tree", requiredAttr(), `tree.children[0].children[0].value > 1`,
		),
		"lua stays untyped": luaPredicateStep(
			"order", `return order.extra`,
		),
		"for_each item": typedPredicateStep(
			"count", forEachAttr(), `count > 1`,
		),
		"optional scalar": typedPredicateStep(
			"count", optionalAttr(), `count > 1`,
		),
		"selector reshapes": typedPredicateStep(
			"count", selectorAttr(`count * 2`), `count.x == 1`,
		),
		"collect none": typedPredicateStep(
			"count", noneAttr(), `count.x == 1`,
		),
		"match value read": typedPredicateStep(
			"count", matchAttr(`value > 1`), `true`,
		),
		"bare alias read": typedPredicateStep(
			"acme.count", requiredAttr(), `count > 1`,
		),
		"object output fits": scriptStep(
			`{count: 3}`, "count",
		),
		"absent output fits": scriptStep(
			`{count: order?.extra}`, "count", "order",
		),
		"scalar output fits": scriptStep(
			`3`, "result",
		),
		"unknown result": scriptStep(
			`other`, "count",
		),
		"reference loop": typedPredicateStep(
			"loop", requiredAttr(), `loop.x == 1`,
		),
	} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, checkSchemas(t, st))
		})
	}
}

func TestArgExSchemasReject(t *testing.T) {
	for name, tc := range map[string]struct {
		step *api.Step
		want error
		msg  string
	}{
		"mismatched field": {
			step: typedPredicateStep("order", requiredAttr(), `order.total + "x" == "a"`),
			want: script.ErrArgExInput,
			msg:  `order.total is string in the expression and number in the schema`,
		},
		"absent closed field": {
			step: typedPredicateStep("order", requiredAttr(), `order.extra == 1`),
			want: script.ErrArgExInput,
			msg:  `order.extra is absent from the schema`,
		},
		"absent element field": {
			step: typedPredicateStep("order", requiredAttr(), `order.items | any i: i.qty == 1`),
			want: script.ErrArgExInput,
			msg:  `order.items[].qty is absent from the schema`,
		},
		"absent recursive field": {
			step: typedPredicateStep("tree", requiredAttr(), `tree.children[0].valu == 1`),
			want: script.ErrArgExInput,
			msg:  `tree.children[].valu is absent from the schema`,
		},
		"collected array": {
			step: typedPredicateStep("count", collectAllAttr(), `count > 1`),
			want: script.ErrArgExInput,
			msg:  `count is number in the expression and array in the schema`,
		},
		"optional scalar access": {
			step: typedPredicateStep("count", optionalAttr(), `count.x == 1`),
			want: script.ErrArgExInput,
			msg:  `count is object in the expression and number|missing in the schema`,
		},
		"const value read": {
			step: typedPredicateStep("count", constAttr("3"), `count + "x" == "a"`),
			want: script.ErrArgExInput,
			msg:  `count is string in the expression and number in the schema`,
		},
		"selector input read": {
			step: typedPredicateStep("count", selectorAttr(`count.x`), `true`),
			want: script.ErrArgExInput,
			msg:  `count is object in the expression and number in the schema`,
		},
		"match value access": {
			step: typedPredicateStep("count", matchAttr(`value.x == 1`), `true`),
			want: script.ErrArgExInput,
			msg:  `value is object in the expression and number in the schema`,
		},
		"bare alias access": {
			step: typedPredicateStep("acme.count", requiredAttr(), `count.x == 1`),
			want: script.ErrArgExInput,
			msg:  `count is object in the expression and number in the schema`,
		},
		"object output conflicts": {
			step: scriptStep(`{count: "three"}`, "count"),
			want: script.ErrScriptOutput,
			msg:  `count is string in the expression and number|missing in the schema`,
		},
		"output lacks required field": {
			step: scriptStep(`{order: {total: 1}}`, "order"),
			want: script.ErrScriptOutput,
			msg:  `order.items is required by the schema`,
		},
		"scalar output conflicts": {
			step: scriptStep(`"three"`, "result"),
			want: script.ErrScriptOutput,
			msg:  `result is string in the expression and number|missing in the schema`,
		},
		"script reads mismatch": {
			step: scriptStep(`{count: order.total + "x"}`, "count", "order"),
			want: script.ErrArgExInput,
			msg:  `order.total is string in the expression and number in the schema`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkSchemas(t, tc.step)
			assert.ErrorIs(t, err, tc.want)
			assert.ErrorContains(t, err, tc.msg)
		})
	}
}

func checkSchemas(t *testing.T, st *api.Step) error {
	t.Helper()
	schemas := map[api.Name]*jsonschema.Schema{}
	for name := range st.Attributes {
		if src, ok := testSchemas[name]; ok {
			schemas[name] = compileTestSchema(t, src)
		}
	}
	return script.NewRegistry().CheckSchemas(st, schemas)
}

func compileTestSchema(t *testing.T, src string) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(src))
	assert.NoError(t, err)
	c := jsonschema.NewCompiler()
	assert.NoError(t, c.AddResource(testSchemaURL, doc))
	sch, err := c.Compile(testSchemaURL)
	assert.NoError(t, err)
	return sch
}

func typedPredicateStep(name api.Name, attr *api.AttributeSpec, src string) *api.Step {
	st := helpers.NewStepWithPredicate("check", api.ScriptLangArgyll, src, "done")
	st.Attributes[name] = attr
	return st
}

func luaPredicateStep(name api.Name, src string) *api.Step {
	st := helpers.NewStepWithPredicate("check", api.ScriptLangLua, src, "done")
	st.Attributes[name] = requiredAttr()
	return st
}

func scriptStep(src string, output api.Name, inputs ...api.Name) *api.Step {
	st := helpers.NewScriptStep("script", api.ScriptLangArgyll, src, output)
	for _, name := range inputs {
		st.Attributes[name] = requiredAttr()
	}
	return st
}

func requiredAttr() *api.AttributeSpec {
	return &api.AttributeSpec{Role: api.RoleRequired}
}

func constAttr(value string) *api.AttributeSpec {
	return &api.AttributeSpec{
		Role:  api.RoleConst,
		Const: &api.ConstConfig{Value: value},
	}
}

func collectAllAttr() *api.AttributeSpec {
	return &api.AttributeSpec{
		Role:     api.RoleRequired,
		Required: &api.RequiredConfig{Collect: api.InputCollectAll},
	}
}

func forEachAttr() *api.AttributeSpec {
	return &api.AttributeSpec{
		Role: api.RoleRequired,
		Required: &api.RequiredConfig{
			Collect: api.InputCollectAll,
			ForEach: true,
		},
	}
}

func noneAttr() *api.AttributeSpec {
	return &api.AttributeSpec{
		Role:     api.RoleOptional,
		Optional: &api.OptionalConfig{Collect: api.InputCollectNone},
	}
}

func optionalAttr() *api.AttributeSpec {
	return &api.AttributeSpec{Role: api.RoleOptional}
}

func matchAttr(src string) *api.AttributeSpec {
	return &api.AttributeSpec{
		Role: api.RoleRequired,
		Required: &api.RequiredConfig{
			Match: &api.ScriptConfig{
				Language: api.ScriptLangArgyll,
				Source:   src,
			},
		},
	}
}

func selectorAttr(src string) *api.AttributeSpec {
	return &api.AttributeSpec{
		Role: api.RoleRequired,
		Required: &api.RequiredConfig{
			Mapping: &api.MappingConfig{
				Selector: &api.ScriptConfig{
					Language: api.ScriptLangArgyll,
					Source:   src,
				},
			},
		},
	}
}
