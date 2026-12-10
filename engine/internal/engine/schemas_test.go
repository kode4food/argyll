package engine_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/internal/engine"
	"github.com/argyll-systems/argyll/engine/pkg/api"
)

func newTestSchema(name api.Name, schema string) *api.Schema {
	return &api.Schema{
		Name:   name,
		Schema: json.RawMessage(schema),
	}
}

func stepWithValue(id api.StepID, name api.Name, attr *api.AttributeSpec) *api.Step {
	st := helpers.NewSimpleStep(id)
	st.Attributes[name] = attr
	st.Attributes["result"] = &api.AttributeSpec{Role: api.RoleOutput}
	return st
}

func constAttr(value string) *api.AttributeSpec {
	return &api.AttributeSpec{
		Role:  api.RoleConst,
		Const: &api.ConstConfig{Value: value},
	}
}

func defaultAttr(collect api.InputCollect, value string) *api.AttributeSpec {
	return &api.AttributeSpec{
		Role: api.RoleOptional,
		Optional: &api.OptionalConfig{
			Collect: collect,
			Default: value,
		},
	}
}

func TestSchemaLifecycle(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		s := newTestSchema("urn:acme:billing/count", `{"type":"integer"}`)
		assert.NoError(t, env.Engine.RegisterSchema(s))
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema(s.Name, `{ "type": "integer" }`)))
		assert.ErrorIs(t,
			env.Engine.RegisterSchema(newTestSchema(s.Name, `{"type":"number"}`)),
			api.ErrSchemaExists)

		res, err := env.Engine.GetSchema(s.Name)
		assert.NoError(t, err)
		assert.JSONEq(t, `{"type":"integer"}`, string(res.Schema))

		// Numbers beyond float64 precision still count as a change
		big := `{"type":"integer","maximum":9007199254740992}`
		assert.NoError(t, env.Engine.UpdateSchema(newTestSchema(s.Name, big)))
		bigger := `{"type":"integer","maximum":9007199254740993}`
		assert.NoError(t, env.Engine.UpdateSchema(newTestSchema(s.Name, bigger)))
		res, err = env.Engine.GetSchema(s.Name)
		assert.NoError(t, err)
		assert.Equal(t, bigger, string(res.Schema))

		assert.NoError(t, env.Engine.UpdateSchema(newTestSchema(s.Name, `{"type":"number"}`)))
		assert.ErrorIs(t,
			env.Engine.UpdateSchema(newTestSchema("missing", `{"type":"number"}`)),
			api.ErrSchemaNotFound)

		list, err := env.Engine.ListSchemas()
		assert.NoError(t, err)
		if assert.Len(t, list, 1) {
			assert.JSONEq(t, `{"type":"number"}`, string(list[0].Schema))
		}

		assert.NoError(t, env.Engine.UnregisterSchema(s.Name))
		_, err = env.Engine.GetSchema(s.Name)
		assert.ErrorIs(t, err, api.ErrSchemaNotFound)
		assert.ErrorIs(t, env.Engine.UnregisterSchema(s.Name), api.ErrSchemaNotFound)
	})
}

func TestSchemaCompile(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("local", `{
			"$defs": {"id": {"type": "string"}},
			"type": "object",
			"properties": {"id": {"$ref": "#/$defs/id"}}
		}`)))
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("dialect", `{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"type": "string"
		}`)))

		err := env.Engine.RegisterSchema(
			newTestSchema("remote", `{"$ref": "https://example.com/s"}`),
		)
		assert.ErrorIs(t, err, engine.ErrSchemaExternalRef)

		for name, schema := range map[api.Name]string{
			"bad-type": `{"type": 5}`,
			"external": `{"$ref": "https://example.com/schema.json"}`,
			"not-json": `{`,
			"empty":    ``,
		} {
			err := env.Engine.RegisterSchema(newTestSchema(name, schema))
			assert.ErrorIs(t, err, api.ErrInvalidSchema)
		}
	})
}

func TestSchemaStepValues(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("count", `{"type":"integer"}`)))

		assert.NoError(t, env.Engine.RegisterStep(
			stepWithValue("const-ok", "count", constAttr("3")),
		))
		assert.ErrorIs(t, env.Engine.RegisterStep(
			stepWithValue("const-bad", "count", constAttr(`"three"`)),
		), api.ErrInvalidStep)

		assert.NoError(t, env.Engine.RegisterStep(
			stepWithValue("first-ok", "count", defaultAttr(api.InputCollectFirst, "1")),
		))
		assert.NoError(t, env.Engine.RegisterStep(
			stepWithValue("all-ok", "count", defaultAttr(api.InputCollectAll, "[1, 2]")),
		))
		assert.ErrorIs(t, env.Engine.RegisterStep(
			stepWithValue("all-scalar", "count", defaultAttr(api.InputCollectAll, "1")),
		), api.ErrInvalidStep)
		assert.ErrorIs(t, env.Engine.RegisterStep(
			stepWithValue("some-bad", "count", defaultAttr(api.InputCollectSome, `[1, "2"]`)),
		), api.ErrInvalidStep)
	})
}

func TestSchemaStepValueProblems(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("like/probability", `{
			"type": "number", "minimum": 0, "maximum": 1
		}`)))
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("order", `{
			"$defs": {"qty": {"type": "integer", "exclusiveMinimum": 0}},
			"type": "object",
			"properties": {"sku": {"type": "string"}, "qty": {"$ref": "#/$defs/qty"}},
			"required": ["sku"]
		}`)))

		for name, tc := range map[api.StepID]struct {
			attr *api.AttributeSpec
			name api.Name
			want api.ProblemErrors
		}{
			"const-range": {
				name: "like/probability",
				attr: constAttr("2"),
				want: api.ProblemErrors{{
					Detail:  "like/probability value should be at most 1, got 2",
					Pointer: "/attributes/like~1probability/const/value",
				}},
			},
			"const-nested": {
				name: "order",
				attr: constAttr(`{"sku": 3}`),
				want: api.ProblemErrors{{
					Detail:  "order.sku value should be of type string, got number",
					Pointer: "/attributes/order/const/value",
				}},
			},
			"const-reference": {
				name: "order",
				attr: constAttr(`{"qty": 0}`),
				want: api.ProblemErrors{
					{
						Detail:  "order value should have sku",
						Pointer: "/attributes/order/const/value",
					},
					{
						Detail:  "order.qty value should be greater than 0, got 0",
						Pointer: "/attributes/order/const/value",
					},
				},
			},
			"default-items": {
				name: "like/probability",
				attr: defaultAttr(api.InputCollectAll, `[0.5, -1, 2]`),
				want: api.ProblemErrors{
					{
						Detail:  "like/probability[1] default should be at least 0, got -1",
						Pointer: "/attributes/like~1probability/optional/default",
					},
					{
						Detail:  "like/probability[2] default should be at most 1, got 2",
						Pointer: "/attributes/like~1probability/optional/default",
					},
				},
			},
		} {
			t.Run(string(name), func(t *testing.T) {
				err := env.Engine.RegisterStep(stepWithValue(name, tc.name, tc.attr))
				errs, ok := errors.AsType[api.ProblemErrors](err)
				assert.True(t, ok)
				assert.Equal(t, tc.want, errs)
				assert.EqualError(t, err, "invalid step: "+tc.want.Error())
			})
		}
	})
}

func TestSchemaViolationMessages(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		for name, tc := range map[api.Name]struct {
			schema string
			value  string
			want   string
		}{
			"type": {
				schema: `{"type": "string"}`,
				value:  `3`,
				want:   "type value should be of type string, got number",
			},
			"enum": {
				schema: `{"enum": ["a", "b"]}`,
				value:  `"c"`,
				want:   `enum value should be one of "a", "b", got "c"`,
			},
			"const": {
				schema: `{"const": 1}`,
				value:  `2`,
				want:   "const value should be 1, got 2",
			},
			"min-properties": {
				schema: `{"minProperties": 2}`,
				value:  `{"a": 1}`,
				want:   "min-properties value should have a property count of at least 2, got 1",
			},
			"max-properties": {
				schema: `{"maxProperties": 1}`,
				value:  `{"a": 1, "b": 2}`,
				want:   "max-properties value should have a property count of at most 1, got 2",
			},
			"min-items": {
				schema: `{"minItems": 2}`,
				value:  `[1]`,
				want:   "min-items value should have an item count of at least 2, got 1",
			},
			"max-items": {
				schema: `{"maxItems": 1}`,
				value:  `[1, 2]`,
				want:   "max-items value should have an item count of at most 1, got 2",
			},
			"closed-items": {
				schema: `{"prefixItems": [{}], "items": false}`,
				value:  `[1, 2]`,
				want:   "closed-items[1] value should be left out",
			},
			"required": {
				schema: `{"required": ["sku", "qty"]}`,
				value:  `{}`,
				want:   "required value should have sku, qty",
			},
			"dependent": {
				schema: `{"dependentRequired": {"a": ["b"]}}`,
				value:  `{"a": 1}`,
				want:   "dependent value should have b alongside a",
			},
			"closed-object": {
				schema: `{"properties": {"a": {}}, "additionalProperties": false}`,
				value:  `{"a": 1, "x": 2}`,
				want:   "closed-object value should leave out x",
			},
			"field-names": {
				schema: `{"propertyNames": {"maxLength": 1}}`,
				value:  `{"ab": 1}`,
				want:   "field-names value should rename ab",
			},
			"unique": {
				schema: `{"uniqueItems": true}`,
				value:  `[1, 1]`,
				want:   "unique value should hold unique items, got a repeat at [0] and [1]",
			},
			"contains": {
				schema: `{"contains": {"type": "string"}}`,
				value:  `[1]`,
				want:   "contains value should include an item its schema requires",
			},
			"min-contains": {
				schema: `{"contains": {"type": "string"}, "minContains": 2}`,
				value:  `["a", 1]`,
				want: "min-contains value should include at least 2 of the items its schema " +
					"requires, got 1",
			},
			"max-contains": {
				schema: `{"contains": {"type": "string"}, "maxContains": 1}`,
				value:  `["a", "b"]`,
				want: "max-contains value should include at most 1 of the items its schema " +
					"limits, got 2",
			},
			"min-length": {
				schema: `{"minLength": 3}`,
				value:  `"ab"`,
				want:   "min-length value should have a length of at least 3, got 2",
			},
			"max-length": {
				schema: `{"maxLength": 1}`,
				value:  `"ab"`,
				want:   "max-length value should have a length of at most 1, got 2",
			},
			"pattern": {
				schema: `{"pattern": "^a"}`,
				value:  `"b"`,
				want:   `pattern value should match the pattern ^a, got "b"`,
			},
			"minimum": {
				schema: `{"minimum": 0}`,
				value:  `-1`,
				want:   "minimum value should be at least 0, got -1",
			},
			"maximum": {
				schema: `{"maximum": 1}`,
				value:  `1.5`,
				want:   "maximum value should be at most 1, got 1.5",
			},
			"exclusive-minimum": {
				schema: `{"exclusiveMinimum": 0}`,
				value:  `0`,
				want:   "exclusive-minimum value should be greater than 0, got 0",
			},
			"exclusive-maximum": {
				schema: `{"exclusiveMaximum": 1}`,
				value:  `1`,
				want:   "exclusive-maximum value should be less than 1, got 1",
			},
			"multiple-of": {
				schema: `{"multipleOf": 2}`,
				value:  `3`,
				want:   "multiple-of value should be a multiple of 2, got 3",
			},
			"all-of": {
				schema: `{"allOf": [{"type": "number"}]}`,
				value:  `"a"`,
				want:   "all-of value should be of type number, got string",
			},
			"any-of": {
				schema: `{"anyOf": [{"type": "string"}, {"type": "boolean"}]}`,
				value:  `1`,
				want:   "any-of value should take one of the forms its schema allows",
			},
			"one-of-none": {
				schema: `{"oneOf": [{"type": "string"}, {"type": "boolean"}]}`,
				value:  `1`,
				want:   "one-of-none value should take one of the forms its schema allows",
			},
			"one-of-many": {
				schema: `{"oneOf": [{"type": "number"}, {"minimum": 0}]}`,
				value:  `1`,
				want:   "one-of-many value should take exactly one of the forms its schema allows",
			},
			"not": {
				schema: `{"not": {"type": "string"}}`,
				value:  `"a"`,
				want:   "not value should take a form its schema allows",
			},
			"false": {
				schema: `{"properties": {"x": false}}`,
				value:  `{"x": 1}`,
				want:   "false.x value should be left out",
			},
			"numeric-key": {
				schema: `{"properties": {"2024": {"type": "string"}}}`,
				value:  `{"2024": 1}`,
				want:   "numeric-key.2024 value should be of type string, got number",
			},
			"nested-item": {
				schema: `{"items": {"properties": {"sku": {"type": "string"}}}}`,
				value:  `[{"sku": "a"}, {"sku": 3}]`,
				want:   "nested-item[1].sku value should be of type string, got number",
			},
		} {
			t.Run(string(name), func(t *testing.T) {
				assert.NoError(t, env.Engine.RegisterSchema(newTestSchema(name, tc.schema)))
				err := env.Engine.RegisterStep(
					stepWithValue(api.StepID(name), name, constAttr(tc.value)),
				)
				errs, ok := errors.AsType[api.ProblemErrors](err)
				assert.True(t, ok)
				assert.Equal(t, api.ProblemErrors{{
					Detail:  tc.want,
					Pointer: "/attributes/" + string(name) + "/const/value",
				}}, errs)
			})
		}
	})
}

func TestSchemaInUse(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.RegisterStep(
			stepWithValue("label", "count", constAttr(`"three"`)),
		))
		assert.ErrorIs(t,
			env.Engine.RegisterSchema(newTestSchema("count", `{"type":"integer"}`)),
			engine.ErrSchemaInUse)

		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("count", `{"type":"string"}`)))
		assert.ErrorIs(t,
			env.Engine.UpdateSchema(newTestSchema("count", `{"type":"integer"}`)),
			engine.ErrSchemaInUse)
	})
}

func TestSchemaScriptConsumers(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		pred := helpers.NewStepWithPredicate("check", api.ScriptLangArgyll, `count > 1`, "done")
		pred.Attributes["count"] = &api.AttributeSpec{Role: api.RoleRequired}
		assert.NoError(t, env.Engine.RegisterStep(pred))
		assert.ErrorIs(t,
			env.Engine.RegisterSchema(newTestSchema("count", `{"type":"object"}`)),
			engine.ErrSchemaInUse)
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("count", `{"type":"number"}`)))

		sc := helpers.NewScriptStep("script", api.ScriptLangArgyll, `{total: "three"}`, "total")
		assert.NoError(t, env.Engine.RegisterStep(sc))
		assert.ErrorIs(t,
			env.Engine.RegisterSchema(newTestSchema("total", `{"type":"number"}`)),
			engine.ErrSchemaInUse)

		bad := helpers.NewStepWithPredicate("bad", api.ScriptLangArgyll, `count.x == 1`, "done")
		bad.Attributes["count"] = &api.AttributeSpec{Role: api.RoleRequired}
		assert.ErrorIs(t, env.Engine.RegisterStep(bad), api.ErrInvalidStep)
	})
}

func TestSchemaPlanSnapshot(t *testing.T) {
	helpers.WithTestEnv(t, func(env *helpers.TestEngineEnv) {
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("count", `{"type":"integer"}`)))
		assert.NoError(t, env.Engine.RegisterSchema(newTestSchema("unused", `{"type":"string"}`)))
		assert.NoError(t, env.Engine.RegisterStep(helpers.NewStepWithOutputs("counter", "count")))

		req := api.ExecutionPlanRequest{Goals: api.Goals{Steps: []api.StepID{"counter"}}}
		pl, err := env.Engine.PreviewPlan(req)
		assert.NoError(t, err)

		assert.NoError(t, env.Engine.UpdateSchema(newTestSchema("count", `{"type":"number"}`)))

		if assert.Len(t, pl.Schemas, 1) {
			assert.JSONEq(t, `{"type":"integer"}`, string(pl.Schemas["count"].Schema))
		}
	})
}
