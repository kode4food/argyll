package engine_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/argyll/engine/internal/assert/helpers"
	"github.com/kode4food/argyll/engine/internal/engine"
	"github.com/kode4food/argyll/engine/pkg/api"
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
