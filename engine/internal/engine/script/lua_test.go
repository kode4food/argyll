package script_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/internal/assert/helpers"
	"github.com/argyll-systems/argyll/engine/internal/engine"
	"github.com/argyll-systems/argyll/engine/internal/engine/script"
	"github.com/argyll-systems/argyll/engine/pkg/api"
)

func TestLuaCompile(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "test",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Source:   "return {result = a + b}",
			Language: api.ScriptLangLua,
		},
		Attributes: api.AttributeSpecs{
			"a":      {Role: api.RoleRequired},
			"b":      {Role: api.RoleRequired},
			"result": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)
	assert.NotNil(t, comp)
}

func TestLuaEvaluateScript(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "test",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Source:   "return {result = a + b}",
			Language: api.ScriptLangLua,
		},
		Attributes: api.AttributeSpecs{
			"a":      {Role: api.RoleRequired},
			"b":      {Role: api.RoleRequired},
			"result": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	args := api.Args{
		"a": 5,
		"b": 10,
	}

	result, err := evalScript(env, comp, st, args)
	assert.NoError(t, err)

	assert.Contains(t, result, api.Name("result"))
	assert.Equal(t, 15, result["result"])
}

func TestLuaEvaluatePredicate(t *testing.T) {
	env := script.NewLuaEnv()

	tests := []struct {
		name      string
		predicate string
		args      api.Args
		expected  bool
	}{
		{
			name:      "true_condition",
			predicate: "return x > 10",
			args:      api.Args{"x": 15},
			expected:  true,
		},
		{
			name:      "false_condition",
			predicate: "return x > 10",
			args:      api.Args{"x": 5},
			expected:  false,
		},
		{
			name:      "complex_condition",
			predicate: "return x > 10 and y < 20",
			args: api.Args{
				"x": 15,
				"y": 15,
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &api.Step{
				ID:   "test",
				Type: api.StepTypeService,
				Predicate: &api.ScriptConfig{
					Source:   tt.predicate,
					Language: api.ScriptLangLua,
				},
				Attributes: api.AttributeSpecs{
					"x": {Role: api.RoleRequired},
					"y": {Role: api.RoleRequired},
				},
			}

			comp, err := env.Compile(st, &api.ScriptConfig{
				Source:   tt.predicate,
				Language: api.ScriptLangLua,
			})
			assert.NoError(t, err)

			result, err := evalPredicate(env, comp, st, tt.args)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestLuaEvaluateMatch(t *testing.T) {
	env := script.NewLuaEnv()
	cfg := &api.ScriptConfig{
		Source:   `return value.kind == "email" and value.region == "us"`,
		Language: api.ScriptLangLua,
	}
	comp, err := env.Compile(script.MatchStep, cfg)
	assert.NoError(t, err)

	matched, err := evalMatch(env, comp, map[string]any{
		"kind":   "email",
		"region": "us",
	})
	assert.NoError(t, err)
	assert.True(t, matched)

	matched, err = evalMatch(env, comp, map[string]any{
		"kind":   "email",
		"region": "eu",
	})
	assert.NoError(t, err)
	assert.False(t, matched)
}

func TestLuaValidate(t *testing.T) {
	env := script.NewLuaEnv()

	tests := []struct {
		name        string
		script      string
		expectError bool
	}{
		{name: "valid_script", script: "return {result = 42}", expectError: false},
		{name: "invalid_syntax", script: "return {result =", expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &api.Step{
				ID:   "test",
				Type: api.StepTypeScript,
			}
			err := env.Validate(st, tt.script)
			if tt.expectError {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestLuaScriptCache(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "test",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Source:   "return {result = a + b}",
			Language: api.ScriptLangLua,
		},
		Attributes: api.AttributeSpecs{
			"a":      {Role: api.RoleRequired},
			"b":      {Role: api.RoleRequired},
			"result": {Role: api.RoleRequired},
		},
	}

	proc1, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	proc2, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	assert.Equal(t, proc1, proc2)
}

// more scripts than a single state keeps loaded, so its chunk table is dropped and rebuilt midway
func TestLuaChunkTableReset(t *testing.T) {
	env := script.NewLuaEnv()

	for i := range 300 {
		comp, err := env.Compile(script.MatchStep, &api.ScriptConfig{
			Source:   fmt.Sprintf("return value == %d", i),
			Language: api.ScriptLangLua,
		})
		assert.NoError(t, err)

		matched, err := evalMatch(env, comp, i)
		assert.NoError(t, err)
		assert.True(t, matched)

		matched, err = evalMatch(env, comp, i+1)
		assert.NoError(t, err)
		assert.False(t, matched)
	}
}

func TestLuaCompileViaRegistry(t *testing.T) {
	helpers.WithEngine(t, func(eng *engine.Engine) {
		registry := script.NewRegistry()

		st := &api.Step{
			ID:   "test",
			Type: api.StepTypeScript,
			Script: &api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return {x = 42}",
			},
			Attributes: api.AttributeSpecs{
				"x": {Role: api.RoleRequired},
			},
		}

		pred := &api.Step{
			ID:   "test",
			Type: api.StepTypeService,
			Predicate: &api.ScriptConfig{
				Language: api.ScriptLangLua,
				Source:   "return x > 10",
			},
			Attributes: api.AttributeSpecs{
				"x": {Role: api.RoleRequired},
			},
		}

		scriptComp, err := registry.Compile(st, st.Script)
		assert.NoError(t, err)
		assert.NotNil(t, scriptComp)

		predComp, err := registry.Compile(pred, pred.Predicate)
		assert.NoError(t, err)
		assert.NotNil(t, predComp)
	})
}

func TestLuaComplexConversion(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "complex-types",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source: `
				return {
					bool_val = is_active,
					string_val = name,
					int_val = count,
					float_val = price
				}
			`,
		},
		Attributes: api.AttributeSpecs{
			"is_active":  {Role: api.RoleRequired},
			"name":       {Role: api.RoleRequired},
			"count":      {Role: api.RoleRequired},
			"price":      {Role: api.RoleRequired},
			"bool_val":   {Role: api.RoleRequired},
			"string_val": {Role: api.RoleRequired},
			"int_val":    {Role: api.RoleRequired},
			"float_val":  {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	args := api.Args{
		"is_active": true,
		"name":      "test-item",
		"count":     42,
		"price":     99.99,
	}

	result, err := evalScript(env, comp, st, args)
	assert.NoError(t, err)

	assert.Equal(t, true, result["bool_val"])
	assert.Equal(t, "test-item", result["string_val"])
	assert.Equal(t, 42, result["int_val"])
	assert.Equal(t, 99.99, result["float_val"])
}

func TestLuaArrayTableConversion(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "array-test",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   `return {numbers = {1, 2, 3, 4, 5}, count = 5}`,
		},
		Attributes: api.AttributeSpecs{
			"numbers": {Role: api.RoleRequired},
			"count":   {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	result, err := evalScript(env, comp, st, api.Args{})
	assert.NoError(t, err)

	numbers, ok := result["numbers"].([]any)
	assert.True(t, ok)
	assert.Equal(t, 5, len(numbers))
	assert.Equal(t, 1, numbers[0])
	assert.Equal(t, 5, numbers[4])

	assert.Equal(t, 5, result["count"])
}

func TestLuaInputTypes(t *testing.T) {
	env := script.NewLuaEnv()

	tests := []struct {
		name     string
		script   string
		inputs   api.Args
		expected api.Args
	}{
		{
			name:   "int64_input",
			script: "return {result = val}",
			inputs: api.Args{"val": int64(123456789)},
			expected: api.Args{
				"result": 123456789,
			},
		},
		{
			name:   "float64_input",
			script: "return {result = val * 2}",
			inputs: api.Args{"val": 3.14},
			expected: api.Args{
				"result": 6.28,
			},
		},
		{
			name:   "nil_input",
			script: "return {result = val == nil}",
			inputs: api.Args{"val": nil},
			expected: api.Args{
				"result": true,
			},
		},
		{
			name:   "array_input",
			script: "return {result = #items}",
			inputs: api.Args{"items": []any{1, 2, 3}},
			expected: api.Args{
				"result": 3,
			},
		},
		{
			name:   "map_input",
			script: "return {result = data.key}",
			inputs: api.Args{"data": map[string]any{"key": "value"}},
			expected: api.Args{
				"result": "value",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &api.Step{
				ID:   api.StepID(tt.name),
				Type: api.StepTypeScript,
				Script: &api.ScriptConfig{
					Language: api.ScriptLangLua,
					Source:   tt.script,
				},
				Attributes: api.AttributeSpecs{
					"val":    {Role: api.RoleRequired},
					"items":  {Role: api.RoleRequired},
					"data":   {Role: api.RoleRequired},
					"result": {Role: api.RoleRequired},
				},
			}

			comp, err := env.Compile(st, st.Script)
			assert.NoError(t, err)

			result, err := evalScript(env, comp, st, tt.inputs)
			assert.NoError(t, err)

			for key, expected := range tt.expected {
				assert.Equal(t, expected, result[key])
			}
		})
	}
}

func TestLuaEmptyArray(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "empty-array",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   `return {items = {}}`,
		},
		Attributes: api.AttributeSpecs{
			"items": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	result, err := evalScript(env, comp, st, api.Args{})
	assert.NoError(t, err)

	items, ok := result["items"].(map[string]any)
	assert.True(t, ok)
	assert.Empty(t, items)
}

func TestLuaNestedArrays(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "nested-arrays",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source: `
				return {
					matrix = {{1, 2}, {3, 4}, {5, 6}}
				}
			`,
		},
		Attributes: api.AttributeSpecs{
			"matrix": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	result, err := evalScript(env, comp, st, api.Args{})
	assert.NoError(t, err)

	matrix, ok := result["matrix"].([]any)
	assert.True(t, ok)
	assert.Len(t, matrix, 3)

	row1, ok := matrix[0].([]any)
	assert.True(t, ok)
	assert.Equal(t, 1, row1[0])
	assert.Equal(t, 2, row1[1])
}

func TestLuaNilReturn(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "nil-return",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   "return {result = nil}",
		},
		Attributes: api.AttributeSpecs{
			"result": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	result, err := evalScript(env, comp, st, api.Args{})
	assert.NoError(t, err)
	assert.Nil(t, result["result"])
}

func TestLuaExplicitNil(t *testing.T) {
	env := script.NewLuaEnv()
	compiled, err := env.Compile(&api.Step{}, &api.ScriptConfig{
		Language: api.ScriptLangLua,
		Source:   "return nil",
	})
	assert.NoError(t, err)
	outputs, err := evalScript(env, compiled, nil, nil)
	assert.NoError(t, err)
	assert.Equal(t, api.Args{"result": nil}, outputs)
	_, err = evalPredicate(env, compiled, nil, nil)
	assert.ErrorIs(t, err, script.ErrNotBoolean)
	_, err = evalMatch(env, compiled, nil)
	assert.ErrorIs(t, err, script.ErrNotBoolean)
}

func TestLuaEmptyTable(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "empty-table",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   "return {result = {}}",
		},
		Attributes: api.AttributeSpecs{
			"result": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	result, err := evalScript(env, comp, st, api.Args{})
	assert.NoError(t, err)

	m, ok := result["result"].(map[string]any)
	assert.True(t, ok)
	assert.Empty(t, m)
}

func TestLuaNestedMap(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "nested-map",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source: `
				return {
					result = {
						overall = "medium",
						score = 6,
						reasons = {
							"missing extracted fields",
							"document inconsistencies"
						}
					}
				}
			`,
		},
		Attributes: api.AttributeSpecs{
			"result": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	result, err := evalScript(env, comp, st, api.Args{})
	assert.NoError(t, err)

	m, ok := result["result"].(map[string]any)
	assert.True(t, ok)
	assert.Equal(t, "medium", m["overall"])
	assert.Equal(t, 6, m["score"])

	reasons, ok := m["reasons"].([]any)
	assert.True(t, ok)
	assert.Equal(t, "missing extracted fields", reasons[0])
	assert.Equal(t, "document inconsistencies", reasons[1])
}

func TestLuaLargeArray(t *testing.T) {
	env := script.NewLuaEnv()

	st := &api.Step{
		ID:   "large-array",
		Type: api.StepTypeScript,
		Script: &api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source: `
				local arr = {}
				for i = 1, 10 do
					arr[i] = i * 10
				end
				return {numbers = arr}
			`,
		},
		Attributes: api.AttributeSpecs{
			"numbers": {Role: api.RoleRequired},
		},
	}

	comp, err := env.Compile(st, st.Script)
	assert.NoError(t, err)

	result, err := evalScript(env, comp, st, api.Args{})
	assert.NoError(t, err)

	numbers, ok := result["numbers"].([]any)
	assert.True(t, ok)
	assert.Len(t, numbers, 10)
	assert.Equal(t, 10, numbers[0])
	assert.Equal(t, 100, numbers[9])
}

func TestLuaPrelude(t *testing.T) {
	env := script.NewLuaEnv()
	match := func(src string, tags []any) bool {
		comp, err := env.Compile(script.MatchStep, &api.ScriptConfig{
			Source:   src,
			Language: api.ScriptLangLua,
		})
		assert.NoError(t, err)
		matched, err := evalMatch(env, comp, map[string]any{
			script.MatchTags: tags,
		})
		assert.NoError(t, err)
		return matched
	}

	tags := []any{"domain:risk", "market:europe"}
	assert.True(t, match(`return has(value.tags, "domain:risk")`, tags))
	assert.False(t, match(`return has(value.tags, "domain:payments")`, tags))
	assert.True(t, match(`return has_prefix(value.tags, "market:")`, tags))
	assert.False(t, match(`return has_prefix(value.tags, "tier:")`, tags))

	// a Step with no tags reaches the helpers as an absent field
	assert.False(t, match(`return has(value.tags, "any")`, nil))
	assert.False(t, match(`return has_prefix(value.tags, "any")`, nil))
}

func TestLuaScriptIsolation(t *testing.T) {
	env := script.NewLuaEnv()
	run := func(src string) (bool, error) {
		comp, err := env.Compile(script.MatchStep, &api.ScriptConfig{
			Source:   src,
			Language: api.ScriptLangLua,
		})
		assert.NoError(t, err)
		return evalMatch(env, comp, map[string]any{})
	}
	helperLives := func(t *testing.T) {
		matched, err := run(`return has({"a"}, "a")`)
		assert.NoError(t, err)
		assert.True(t, matched)
	}

	t.Run("a global write does not reach the next script", func(t *testing.T) {
		matched, err := run(`leak = 1; return true`)
		assert.NoError(t, err)
		assert.True(t, matched)

		matched, err = run(`return leak ~= nil`)
		assert.NoError(t, err)
		assert.False(t, matched)
	})

	// a state keeps a script's chunk loaded, so a repeat runs the same closure and would see
	// anything the last call left behind
	t.Run("a repeated script starts from a clean env", func(t *testing.T) {
		for _, src := range []string{
			`local seen = leak ~= nil
leak = 1
return seen`,
			`local broken = has == nil
has = nil
return broken`,
			`local found = stash ~= nil
stash = function() return 1 end
return found`,
		} {
			for range 3 {
				matched, err := run(src)
				assert.NoError(t, err)
				assert.False(t, matched)
			}
		}
	})

	t.Run("the globals table is out of reach", func(t *testing.T) {
		_, err := run(`_G.has = nil; return true`)
		assert.ErrorIs(t, err, script.ErrLuaExecution)
		helperLives(t)
	})

	t.Run("the environment metatable is out of reach", func(t *testing.T) {
		_, err := run(`getmetatable(_ENV).__index.has = nil; return true`)
		assert.ErrorIs(t, err, script.ErrLuaExecution)
		helperLives(t)
	})

	t.Run("a library table refuses writes", func(t *testing.T) {
		_, err := run(`string.rep = nil; return true`)
		assert.ErrorIs(t, err, script.ErrLuaExecution)

		matched, err := run(`return string.rep("a", 2) == "aa"`)
		assert.NoError(t, err)
		assert.True(t, matched)
	})

	t.Run("a library table still reads through", func(t *testing.T) {
		matched, err := run(`return table.concat({"a", "b"}) == "ab"
			and math.max(1, 2) == 2`)
		assert.NoError(t, err)
		assert.True(t, matched)
	})

	t.Run("raw writes do not survive a call", func(t *testing.T) {
		for range 3 {
			matched, err := run(`local clean = string.rep("a", 2) == "aa"
rawset(string, "rep", function() return "corrupt" end)
return clean`)
			assert.NoError(t, err)
			assert.True(t, matched)
		}
	})
}

func TestLuaInputNames(t *testing.T) {
	env := script.NewLuaEnv()

	tests := []struct {
		name     string
		inputs   api.Args
		script   string
		expected any
	}{
		{
			name:     "qualified_name_through_this",
			inputs:   api.Args{"urn:acme:order": map[string]any{"id": 7}},
			script:   `return {out = this["urn:acme:order"].id}`,
			expected: 7,
		},
		{
			name:     "keyword_name_through_this",
			inputs:   api.Args{"end": 3},
			script:   `return {out = this["end"]}`,
			expected: 3,
		},
		{
			name:     "input_named_this",
			inputs:   api.Args{"this": 5},
			script:   `return {out = this["this"]}`,
			expected: 5,
		},
		{
			name: "inputs_stay_off_env",
			inputs: api.Args{
				"urn:acme:order": 1,
				"user_id":        2,
			},
			script:   `return {out = _ENV["urn:acme:order"] == nil}`,
			expected: true,
		},
		{
			name:     "name_is_never_source",
			inputs:   api.Args{"x = 1 local y": 2},
			script:   `return {out = x == nil and this["x = 1 local y"]}`,
			expected: 2,
		},
		{
			name: "locals_keep_positions_around_receiver",
			inputs: api.Args{
				"a":   1,
				"b-c": 10,
				"d":   100,
			},
			script:   `return {out = a + this["b-c"] + d}`,
			expected: 111,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, evalInputs(t, evalInputsArgs{
				env:      env,
				language: api.ScriptLangLua,
				script:   tt.script,
				inputs:   tt.inputs,
			}))
		})
	}

	t.Run("absent_input_shadows_library", func(t *testing.T) {
		assert.Equal(t, true, evalInputs(t, evalInputsArgs{
			env:      env,
			language: api.ScriptLangLua,
			script:   `return {out = math == nil}`,
			optional: []api.Name{"math"},
		}))
	})
}
