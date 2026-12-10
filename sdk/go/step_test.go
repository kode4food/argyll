package argyll_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	argyll "github.com/argyll-systems/argyll/sdk/go"
)

func TestNewStep(t *testing.T) {
	name := api.Name("Test Step")
	client := testClient()

	st, err := client.NewStep().WithName(name).WithEndpoint("http://example.com").Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepID("test-step"), st.ID)
	assert.Equal(t, name, st.Name)
	assert.Equal(t, api.StepTypeService, st.Type)
	assert.Equal(t, int64(30000), st.HTTP.Invoke.Timeout)
}

func TestNewStepIDGeneration(t *testing.T) {
	tests := []struct {
		name       string
		stepName   api.Name
		expectedID api.StepID
	}{
		{
			name:       "simple name",
			stepName:   "Test",
			expectedID: "test",
		},
		{
			name:       "multiple words",
			stepName:   "Test Step",
			expectedID: "test-step",
		},
		{
			name:       "camel case",
			stepName:   "TestStepName",
			expectedID: "test-step-name",
		},
		{
			name:       "with underscores",
			stepName:   "test_step_name",
			expectedID: "test-step-name",
		},
		{
			name:       "already snake case",
			stepName:   "test-step",
			expectedID: "test-step",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, err := testClient().NewStep().
				WithName(tt.stepName).
				WithEndpoint("http://example.com").
				Build()

			assert.NoError(t, err)
			assert.Equal(t, tt.expectedID, st.ID)
		})
	}
}

func TestWithID(t *testing.T) {
	customID := "custom-id"
	st, err := testClient().NewStep().
		WithName("Test Step").
		WithID(customID).
		WithEndpoint("http://example.com").
		Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepID(customID), st.ID)
	assert.Equal(t, api.Name("Test Step"), st.Name)
}

func TestStepWithEmptyTags(t *testing.T) {
	st := testClient().NewStep().WithName("Test")

	assert.Equal(t, st, st.WithTags())
}

func TestNameKeepsID(t *testing.T) {
	st, err := testClient().NewStep().
		WithID("custom-id").
		WithName("Test Step").
		WithEndpoint("http://example.com").
		Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepID("custom-id"), st.ID)
	assert.Equal(t, api.Name("Test Step"), st.Name)
}

func TestRequiredArg(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		Required("input1").
		Required("input2").
		Build()

	assert.NoError(t, err)
	assert.Len(t, st.Attributes, 2)
	assert.Contains(t, st.Attributes, api.Name("input1"))
	assert.EqualValues(t, api.RoleRequired, st.Attributes["input1"].Role)
}

func TestOptionalArg(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		Optional("optional1", "").
		Optional("optional2", "42").
		Build()

	assert.NoError(t, err)
	assert.Len(t, st.Attributes, 2)
	assert.Contains(t, st.Attributes, api.Name("optional1"))
	assert.EqualValues(t, api.RoleOptional, st.Attributes["optional1"].Role)
	assert.EqualValues(t, "42", st.Attributes["optional2"].Optional.Default)
}

func TestConstArg(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		Const("const1", `"fixed"`).
		Build()

	assert.NoError(t, err)
	assert.Len(t, st.Attributes, 1)
	assert.Contains(t, st.Attributes, api.Name("const1"))
	assert.EqualValues(t, api.RoleConst, st.Attributes["const1"].Role)
	assert.EqualValues(t, `"fixed"`, st.Attributes["const1"].Const.Value)
}

func TestMetaArg(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		Meta("flow_id", api.MetaFlowID).
		Build()

	assert.NoError(t, err)
	assert.Len(t, st.Attributes, 1)
	assert.EqualValues(t, api.RoleMeta, st.Attributes["flow_id"].Role)
	assert.Equal(t, api.MetaFlowID, st.Attributes["flow_id"].Meta.Key)
}

func TestMetricArg(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		Metric("took", api.ScriptConfig{Language: api.ScriptLangArgyll, Source: "elapsed"}).
		Metric("tries", api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   "return work.attempts.total",
		}).
		Build()

	assert.NoError(t, err)
	assert.Len(t, st.Attributes, 2)
	assert.EqualValues(t, api.RoleMetric, st.Attributes["took"].Role)
	assert.Equal(t, &api.ScriptConfig{
		Language: api.ScriptLangArgyll,
		Source:   "elapsed",
	}, st.Attributes["took"].MetricSelector())
	assert.Equal(t, api.ScriptLangLua, st.Attributes["tries"].MetricSelector().Language)
}

func TestMetricRequiresLanguage(t *testing.T) {
	_, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		Metric("took", api.ScriptConfig{Source: "elapsed"}).
		Build()
	assert.ErrorIs(t, err, api.ErrScriptLanguageEmpty)
}

func TestOutputArg(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		Output("output1").
		Output("output2").
		Build()

	assert.NoError(t, err)
	assert.Len(t, st.Attributes, 2)
	assert.Contains(t, st.Attributes, api.Name("output1"))
	assert.EqualValues(t, api.RoleOutput, st.Attributes["output1"].Role)
}

func TestWithEndpoint(t *testing.T) {
	endpoint := "http://example.com/step"
	st, err := testClient().NewStep().WithName("Test").WithEndpoint(endpoint).Build()

	assert.NoError(t, err)
	assert.NotNil(t, st.HTTP)
	assert.Equal(t, endpoint, st.HTTP.Invoke.Endpoint)
	assert.Equal(t, api.StepTypeService, st.Type)
}

func TestWithMethod(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com/step").
		WithMethod("get").
		Build()

	assert.NoError(t, err)
	assert.NotNil(t, st.HTTP)
	assert.Equal(t, "GET", st.HTTP.Invoke.Method)
	assert.Equal(t, api.StepTypeService, st.Type)
}

func TestWithMethodInvalid(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com/step").
		WithMethod("patch").
		Build()

	assert.Error(t, err)
	assert.Nil(t, st)
}

func TestWithScript(t *testing.T) {
	script := api.ScriptConfig{
		Language: api.ScriptLangLua,
		Source:   "return {result = 1 + 2}",
	}
	st, err := testClient().NewStep().WithName("Test").WithScript(script).Build()

	assert.NoError(t, err)
	assert.NotNil(t, st.Script)
	assert.Equal(t, script.Source, st.Script.Source)
	assert.Equal(t, script.Language, st.Script.Language)
	assert.Equal(t, api.StepTypeScript, st.Type)
}

func TestWithScriptInvalid(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithScript(api.ScriptConfig{
			Language: "custom-lang",
			Source:   "custom script",
		}).
		Build()

	assert.Error(t, err)
	assert.Nil(t, st)
}

func TestWithHealthCheck(t *testing.T) {
	healthCheck := "http://example.com/health"
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com/step").
		WithHealthCheck(healthCheck).
		Build()

	assert.NoError(t, err)
	assert.NotNil(t, st.HTTP)
	assert.Equal(t, healthCheck, st.HTTP.Health)
}

func TestWithTimeout(t *testing.T) {
	timeout := api.Minute
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		WithTimeout(timeout).
		Build()

	assert.NoError(t, err)
	assert.Equal(t, timeout, st.HTTP.Invoke.Timeout)
}

func TestWithType(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		WithType(api.StepTypeService).
		Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepTypeService, st.Type)
}

func TestWithAsyncInvoke(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		WithAsyncInvoke().
		Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepTypeService, st.Type)
	assert.Equal(t, api.ActionModeAsync, st.HTTP.Invoke.DefaultedMode())
}

func TestWithSyncInvoke(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		WithSyncInvoke().
		Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepTypeService, st.Type)
	assert.Equal(t, api.ActionModeSync, st.HTTP.Invoke.DefaultedMode())
}

func TestWithFlowGoals(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Flow Step").
		WithFlowSpace("payments").
		WithFlowGoals(api.Goals{Steps: []api.StepID{"goal-a", "goal-b"}}).
		Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepTypeFlow, st.Type)
	assert.Equal(t,
		api.Goals{Steps: []api.StepID{"goal-a", "goal-b"}}, st.Flow.Goals)
	assert.Equal(t, api.SpaceID("payments"), st.Flow.SpaceID)
}

func TestWithPredicate(t *testing.T) {
	predicate := "return x > 10"
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		WithPredicate(api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   predicate,
		}).
		Build()

	assert.NoError(t, err)
	assert.NotNil(t, st.Predicate)
	assert.Equal(t, api.ScriptLangLua, st.Predicate.Language)
	assert.Equal(t, predicate, st.Predicate.Source)
}

func TestWithMatch(t *testing.T) {
	src := `return value == "email"`

	t.Run("required attribute", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Test").
			WithEndpoint("http://example.com").
			Required("kind").
			WithMatch("kind", api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   src,
			}).
			Build()

		assert.NoError(t, err)
		assert.NotNil(t, st.Attributes["kind"].Required.Match)
		assert.Equal(t, api.ScriptLangLua, st.Attributes["kind"].Required.Match.Language)
		assert.Equal(t, src, st.Attributes["kind"].Required.Match.Source)
	})

	t.Run("optional attribute", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Test").
			WithEndpoint("http://example.com").
			Optional("kind", `""`).
			WithMatch("kind", api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   src,
			}).
			Build()

		assert.NoError(t, err)
		assert.NotNil(t, st.Attributes["kind"].Optional.Match)
		assert.Equal(t, api.ScriptLangLua, st.Attributes["kind"].Optional.Match.Language)
		assert.Equal(t, src, st.Attributes["kind"].Optional.Match.Source)
	})
}

func TestBuildValidHTTPStep(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test Step").
		WithEndpoint("http://example.com/step").
		Required("input").
		Output("output").
		Build()

	assert.NoError(t, err)
	assert.NotNil(t, st)
	assert.Equal(t, api.StepID("test-step"), st.ID)
}

func TestBuildValidScriptStep(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Script Step").
		WithScript(api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   "return {result = 42}",
		}).
		Required("input").
		Output("result").
		Build()

	assert.NoError(t, err)
	assert.NotNil(t, st)
	assert.Equal(t, api.StepTypeScript, st.Type)
}

func TestBuildInvalidStep(t *testing.T) {
	_, err := testClient().NewStep().WithName("").Build()

	assert.Error(t, err)
}

func TestChaining(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Chained Step").
		WithEndpoint("http://example.com/step").
		WithHealthCheck("http://example.com/health").
		WithTimeout(45*api.Second).
		Required("req1").
		Required("req2").
		Optional("opt1", "").
		Output("out1").
		Output("out2").
		WithAsyncInvoke().
		Build()

	assert.NoError(t, err)
	assert.Equal(t, api.StepTypeService, st.Type)
	assert.Equal(t, api.ActionModeAsync, st.HTTP.Invoke.DefaultedMode())
	requiredArgs := st.GetRequiredArgs()
	optionalArgs := st.GetOptionalArgs()
	outputArgs := st.GetOutputArgs()
	assert.Len(t, requiredArgs, 2)
	assert.Len(t, optionalArgs, 1)
	assert.Len(t, outputArgs, 2)
	assert.Equal(t, 45*api.Second, st.HTTP.Invoke.Timeout)
}

func TestImmutability(t *testing.T) {
	original := testClient().NewStep().WithName("Test Step")

	modified := original.
		WithID("custom-id").
		Required("input").
		Output("output").
		WithEndpoint("http://example.com").
		WithTimeout(api.Minute)

	_, err1 := original.Build()
	assert.Error(t, err1)

	step2, err2 := modified.Build()
	assert.NoError(t, err2)
	assert.NotNil(t, step2)

	assert.Equal(t, api.StepID("custom-id"), step2.ID)
	assert.Len(t, step2.GetRequiredArgs(), 1)
	assert.Len(t, step2.GetOutputArgs(), 1)
}

func TestImmutabilityMaps(t *testing.T) {
	base := testClient().NewStep().WithName("Test").WithEndpoint("http://example.com")

	builder1 := base.Required("arg1")
	builder2 := base.Required("arg2")

	step1, err1 := builder1.Build()
	assert.NoError(t, err1)
	requiredArgs1 := step1.GetRequiredArgs()
	assert.Len(t, requiredArgs1, 1)
	assert.Contains(t, requiredArgs1, api.Name("arg1"))
	assert.NotContains(t, requiredArgs1, api.Name("arg2"))

	step2, err2 := builder2.Build()
	assert.NoError(t, err2)
	requiredArgs2 := step2.GetRequiredArgs()
	assert.Len(t, requiredArgs2, 1)
	assert.Contains(t, requiredArgs2, api.Name("arg2"))
	assert.NotContains(t, requiredArgs2, api.Name("arg1"))
}

func TestImmutabilityHTTPConfig(t *testing.T) {
	base := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com").
		WithHealthCheck("http://example.com/health")

	modified := base.WithEndpoint("http://different.com")

	step1, err1 := base.Build()
	assert.NoError(t, err1)
	assert.Equal(t, "http://example.com", step1.HTTP.Invoke.Endpoint)
	assert.Equal(t, "http://example.com/health", step1.HTTP.Health)

	step2, err2 := modified.Build()
	assert.NoError(t, err2)
	assert.Equal(t, "http://different.com", step2.HTTP.Invoke.Endpoint)
	assert.Equal(t, "http://example.com/health", step2.HTTP.Health)
}

func TestBuildValidationErrors(t *testing.T) {
	t.Run("missing_endpoint_for_http_step", func(t *testing.T) {
		_, err := testClient().NewStep().WithName("Test").Build()
		assert.ErrorIs(t, err, api.ErrHTTPRequired)
	})

	t.Run("missing_script_for_script_step", func(t *testing.T) {
		_, err := testClient().NewStep().WithName("Test").WithType(api.StepTypeScript).Build()
		assert.ErrorIs(t, err, api.ErrScriptRequired)
	})

	t.Run("invalid_attribute_spec", func(t *testing.T) {
		_, err := testClient().NewStep().
			WithName("Test").
			WithEndpoint("http://example.com").
			Required("").
			Build()
		assert.Error(t, err)
	})

	t.Run("valid_script_step", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Test").
			WithScript(api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return {result = 1 + 2}",
			}).
			Build()
		assert.NoError(t, err)
		assert.NotNil(t, st.Script)
		assert.Equal(t, api.StepTypeScript, st.Type)
	})

	t.Run("lua_predicate", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Test").
			WithEndpoint("http://example.com").
			WithPredicate(api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return count > 10",
			}).
			Build()
		assert.NoError(t, err)
		assert.NotNil(t, st.Predicate)
		assert.Equal(t, api.ScriptLangLua, st.Predicate.Language)
	})
}

func TestStepBuilderChaining(t *testing.T) {
	t.Run("complex_step_building", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Complex Step").
			WithID("complex").
			WithEndpoint("http://example.com/process").
			WithHealthCheck("http://example.com/health").
			WithTimeout(60000).
			Required("user_id").
			Required("data").
			Optional("metadata", "{}").
			Output("result").
			Output("status").
			WithAsyncInvoke().
			Build()

		assert.NoError(t, err)
		assert.Equal(t, api.StepID("complex"), st.ID)
		assert.Equal(t, api.StepTypeService, st.Type)
		assert.Equal(t, api.ActionModeAsync, st.HTTP.Invoke.DefaultedMode())
		assert.Equal(t, int64(60000), st.HTTP.Invoke.Timeout)
		assert.Len(t, st.Attributes, 5)
		assert.Equal(t, api.RoleRequired, st.Attributes["user_id"].Role)
		assert.Equal(t, api.RoleOptional, st.Attributes["metadata"].Role)
		assert.Equal(t, api.RoleOutput, st.Attributes["result"].Role)
	})

	t.Run("step_type_transitions", func(t *testing.T) {
		build := testClient().NewStep().WithName("Test")

		syncStep, err := build.WithEndpoint("http://example.com").WithSyncInvoke().Build()
		assert.NoError(t, err)
		assert.Equal(t, api.StepTypeService, syncStep.Type)
		assert.Equal(t, api.ActionModeSync, syncStep.HTTP.Invoke.DefaultedMode())

		asyncStep, err := build.WithEndpoint("http://example.com").WithAsyncInvoke().Build()
		assert.NoError(t, err)
		assert.Equal(t, api.StepTypeService, asyncStep.Type)
		assert.Equal(t, api.ActionModeAsync, asyncStep.HTTP.Invoke.DefaultedMode())

		scriptStep, err := build.
			WithScript(api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return {result = 1 + 2}",
			}).
			Build()
		assert.NoError(t, err)
		assert.Equal(t, api.StepTypeScript, scriptStep.Type)

		flowStep, err := build.
			WithFlowGoals(api.Goals{Steps: []api.StepID{"goal-a"}}).
			Build()
		assert.NoError(t, err)
		assert.Equal(t, api.StepTypeFlow, flowStep.Type)
	})
}

func TestStepBuilderWithForEach(t *testing.T) {
	t.Run("multiple attributes", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Batch Step").
			WithEndpoint("http://example.com").
			Required("users").
			Optional("groups", "[]").
			WithCollect(api.InputCollectAll, "users", "groups").
			WithForEach("users", "groups").
			Output("results").
			Build()

		assert.NoError(t, err)
		assert.True(t, st.Attributes["users"].Required.ForEach)
		assert.True(t, st.Attributes["groups"].Optional.ForEach)
	})
}

func TestStepBuilderWithDescription(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Described Step").
		WithEndpoint("http://example.com").
		WithDescription("does a thing").
		Build()

	assert.NoError(t, err)
	assert.Equal(t, "does a thing", st.Description)
}

func TestStepBuilderWithTags(t *testing.T) {
	t.Run("with tags", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Tagged Step").
			WithEndpoint("http://example.com").
			WithTags("team:core", "env:dev").
			Build()

		assert.NoError(t, err)
		assert.Equal(t, api.Tags{"env:dev", "team:core"}, st.Tags)
	})

	t.Run("accumulates and dedupes across calls", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Tagged Step").
			WithEndpoint("http://example.com").
			WithTags("domain:risk", "example").
			WithTags("domain:payments", "example").
			Build()

		assert.NoError(t, err)
		assert.Equal(t, api.Tags{"domain:payments", "domain:risk", "example"}, st.Tags)
	})

	t.Run("does not alias the caller's slice", func(t *testing.T) {
		tags := []string{"team:core"}
		st, err := testClient().NewStep().
			WithName("Tagged Step").
			WithEndpoint("http://example.com").
			WithTags(tags...).
			Build()

		assert.NoError(t, err)
		tags[0] = "mutated"
		assert.Equal(t, api.Tags{"team:core"}, st.Tags)
	})
}

func TestStepHandling(t *testing.T) {
	t.Run("set_memoized", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Memoized Step").
			WithEndpoint("http://example.com").
			WithHandling(api.HandlingMemoized).
			Build()

		assert.NoError(t, err)
		assert.Equal(t, api.HandlingMemoized, st.Handling)
	})

	t.Run("default_standard", func(t *testing.T) {
		st, err := testClient().NewStep().
			WithName("Regular Step").
			WithEndpoint("http://example.com").
			Build()

		assert.NoError(t, err)
		assert.Equal(t, api.HandlingStandard, st.DefaultedHandling())
	})
}

func TestWithCompensate(t *testing.T) {
	compensate := "http://example.com/compensate"
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com/work").
		Required("request").
		Output("result").
		WithCompensate(compensate).
		WithCompensated("request", "result").
		Build()

	assert.NoError(t, err)
	assert.NotNil(t, st.HTTP)
	assert.NotNil(t, st.HTTP.Compensate)
	assert.Equal(t, api.HandlingCompensated, st.Handling)
	assert.Equal(t, compensate, st.HTTP.Compensate.Endpoint)
	assert.True(t, st.Attributes["request"].Compensated)
	assert.True(t, st.Attributes["result"].Compensated)
}

func TestCompensateConfig(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com/work").
		WithTimeout(30 * api.Second).
		WithCompensate("http://example.com/undo").
		WithCompensateMethod("delete").
		WithCompensateTimeout(5 * api.Second).
		Build()

	assert.NoError(t, err)
	assert.NotNil(t, st.HTTP.Compensate)
	assert.Equal(t, "DELETE", st.HTTP.Compensate.Method)
	assert.Equal(t, 5*api.Second, st.HTTP.Compensate.Timeout)
	assert.Equal(t, 5*api.Second, st.HTTP.CompensateTimeout())
}

func TestCompensateTimeout(t *testing.T) {
	st, err := testClient().NewStep().
		WithName("Test").
		WithEndpoint("http://example.com/work").
		WithTimeout(30 * api.Second).
		WithCompensate("http://example.com/undo").
		Build()

	assert.NoError(t, err)
	assert.Equal(t, int64(0), st.HTTP.Compensate.Timeout)
	assert.Equal(t, 30*api.Second, st.HTTP.CompensateTimeout())
}

func testClient() *argyll.Client {
	return argyll.NewClient("http://localhost:8080", 30*time.Second)
}
