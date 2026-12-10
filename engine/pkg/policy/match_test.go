package policy_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/policy"
)

func TestRequiredMatchStatus(t *testing.T) {
	cfg := &api.ScriptConfig{
		Language: api.ScriptLangArgyll,
		Source:   "value.kind",
	}
	matched := func(*api.ScriptConfig, any) (bool, error) {
		return true, nil
	}
	unmatched := func(*api.ScriptConfig, any) (bool, error) {
		return false, nil
	}
	failed := func(*api.ScriptConfig, any) (bool, error) {
		return false, errors.New("boom")
	}

	tests := []struct {
		name     string
		attr     *api.AttributeSpec
		values   []*api.AttributeValue
		provider policy.ProviderSummary
		match    func(*api.ScriptConfig, any) (bool, error)
		expected policy.MatchStatus
		err      bool
	}{
		{
			name:     "not gated",
			attr:     &api.AttributeSpec{Role: api.RoleRequired},
			expected: policy.MatchNotGated,
		},
		{
			name:     "unknown without values",
			attr:     requiredMatch(cfg, api.InputCollectFirst),
			provider: policy.ProviderSummary{},
			match:    matched,
			expected: policy.MatchUnknown,
		},
		{
			name:     "matched",
			attr:     requiredMatch(cfg, api.InputCollectFirst),
			values:   matchValues(map[string]any{"kind": "email"}),
			match:    matched,
			expected: policy.MatchMatched,
		},
		{
			name:     "unmatched",
			attr:     requiredMatch(cfg, api.InputCollectFirst),
			values:   matchValues(map[string]any{"kind": "postal"}),
			provider: terminalProvider(),
			match:    unmatched,
			expected: policy.MatchUnmatched,
		},
		{
			name: "last collect waits for terminal providers",
			attr: requiredMatch(cfg, api.InputCollectLast),
			values: matchValues(
				map[string]any{"kind": "email"}, map[string]any{"kind": "postal"},
			),
			match:    matched,
			expected: policy.MatchUnknown,
		},
		{
			name: "last collect matches after terminal providers",
			attr: requiredMatch(cfg, api.InputCollectLast),
			values: matchValues(
				map[string]any{"kind": "email"}, map[string]any{"kind": "postal"},
			),
			provider: terminalProvider(),
			match:    matched,
			expected: policy.MatchMatched,
		},
		{
			name:     "some collect evaluates individual candidates",
			attr:     requiredMatch(cfg, api.InputCollectSome),
			values:   matchValues("email", "postal"),
			match:    matchString("email"),
			expected: policy.MatchMatched,
		},
		{
			name:     "all collect fails on any unmatched candidate",
			attr:     requiredMatch(cfg, api.InputCollectAll),
			values:   matchValues("email", "postal"),
			match:    matchString("email"),
			expected: policy.MatchUnmatched,
		},
		{
			name:     "all collect matches after terminal providers",
			attr:     requiredMatch(cfg, api.InputCollectAll),
			values:   matchValues("email", "email"),
			provider: terminalProvider(),
			match:    matchString("email"),
			expected: policy.MatchMatched,
		},
		{
			name:     "none collect fails on matched candidate",
			attr:     requiredMatch(cfg, api.InputCollectNone),
			values:   matchValues("email"),
			match:    matchString("email"),
			expected: policy.MatchUnmatched,
		},
		{
			name:     "none collect matches after terminal providers",
			attr:     requiredMatch(cfg, api.InputCollectNone),
			values:   matchValues("postal"),
			provider: terminalProvider(),
			match:    matchString("email"),
			expected: policy.MatchMatched,
		},
		{
			name:     "eval error",
			attr:     requiredMatch(cfg, api.InputCollectFirst),
			values:   matchValues("email"),
			match:    failed,
			expected: policy.MatchUnknown,
			err:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, err := policy.RequiredMatchStatus(policy.RequiredMatchSpec{
				Attr:     tt.attr,
				Values:   tt.values,
				Provider: tt.provider,
				Match:    tt.match,
			})
			assert.Equal(t, tt.err, err != nil)
			assert.Equal(t, tt.expected, status)
		})
	}
}

func TestMatchAllowsNormalDemand(t *testing.T) {
	assert.True(t, policy.MatchAllowsNormalDemand(policy.MatchNotGated))
	assert.True(t, policy.MatchAllowsNormalDemand(policy.MatchMatched))
	assert.False(t, policy.MatchAllowsNormalDemand(policy.MatchUnmatched))
}

func TestMatchCandidateForEachValues(t *testing.T) {
	cfg := &api.ScriptConfig{
		Language: api.ScriptLangLua,
		Source:   "match",
	}
	attr := requiredMatch(cfg, api.InputCollectAll)
	attr.Required.ForEach = true
	calls := 0

	matched, unmatched, err := policy.MatchCandidateValues(
		attr,
		matchValues("keep", "drop", "keep"),
		func(_ *api.ScriptConfig, value any) (bool, error) {
			calls++
			return value == "keep", nil
		},
	)

	assert.NoError(t, err)
	assert.Equal(t, 3, calls)
	assert.Equal(t, 1, unmatched)
	if assert.Len(t, matched, 2) {
		assert.Equal(t, "keep", matched[0].Value)
		assert.Equal(t, "keep", matched[1].Value)
	}
}

func TestMatchAllowsStepSkip(t *testing.T) {
	assert.True(t, policy.MatchAllowsStepSkip(policy.MatchUnmatched))
	assert.False(t, policy.MatchAllowsStepSkip(policy.MatchMatched))
	assert.False(t, policy.MatchAllowsStepSkip(policy.MatchNotGated))
}

func TestStepPrunedByRequiredMatch(t *testing.T) {
	assert.True(t, policy.StepPrunedByRequiredMatch(
		api.StepSkipped, policy.RequiredMatchSkipReason,
	))
	assert.False(t, policy.StepPrunedByRequiredMatch(
		api.StepCompleted, policy.RequiredMatchSkipReason,
	))
	assert.False(t, policy.StepPrunedByRequiredMatch(api.StepSkipped, "other reason"))
}

func TestRequiredMatchStepStatus(t *testing.T) {
	cfg := &api.ScriptConfig{
		Language: api.ScriptLangArgyll,
		Source:   "value.kind",
	}
	st := &api.Step{
		Attributes: api.AttributeSpecs{
			"kind":   requiredMatch(cfg, api.InputCollectFirst),
			"region": requiredMatch(cfg, api.InputCollectFirst),
			"other":  {Role: api.RoleRequired},
		},
	}
	values := map[api.Name][]*api.AttributeValue{
		"kind":   matchValues("email"),
		"region": matchValues("us"),
	}
	valuesFor := func(name api.Name) []*api.AttributeValue {
		return values[name]
	}
	providers := func(api.Name) policy.ProviderSummary {
		return terminalProvider()
	}

	status, err := policy.RequiredMatchStepStatus(policy.RequiredMatchStep{
		Step:      st,
		Values:    valuesFor,
		Providers: providers,
		Match: func(_ *api.ScriptConfig, value any) (bool, error) {
			return value == "email" || value == "us", nil
		},
	})
	assert.NoError(t, err)
	assert.Equal(t, policy.MatchMatched, status)

	status, err = policy.RequiredMatchStepStatus(policy.RequiredMatchStep{
		Step:      st,
		Values:    valuesFor,
		Providers: providers,
		Match: func(_ *api.ScriptConfig, value any) (bool, error) {
			return value == "email", nil
		},
	})
	assert.NoError(t, err)
	assert.Equal(t, policy.MatchUnmatched, status)

	status, err = policy.RequiredMatchStepStatus(policy.RequiredMatchStep{
		Step: st,
		Values: func(name api.Name) []*api.AttributeValue {
			if name == "region" {
				return nil
			}
			return values[name]
		},
		Providers: func(name api.Name) policy.ProviderSummary {
			if name == "region" {
				return policy.ProviderSummary{}
			}
			return terminalProvider()
		},
		Match: func(_ *api.ScriptConfig, value any) (bool, error) {
			return value == "email", nil
		},
	})
	assert.NoError(t, err)
	assert.Equal(t, policy.MatchUnknown, status)
}

func matchString(want string) func(*api.ScriptConfig, any) (bool, error) {
	return func(_ *api.ScriptConfig, value any) (bool, error) {
		return value == want, nil
	}
}

func matchValues(values ...any) []*api.AttributeValue {
	res := make([]*api.AttributeValue, 0, len(values))
	for _, value := range values {
		res = append(res, &api.AttributeValue{Value: value})
	}
	return res
}

func terminalProvider() policy.ProviderSummary {
	return policy.ProviderSummary{
		Terminal:     true,
		AllSucceeded: true,
	}
}

func requiredMatch(cfg *api.ScriptConfig, collect api.InputCollect) *api.AttributeSpec {
	return &api.AttributeSpec{
		Role: api.RoleRequired,
		Required: &api.RequiredConfig{
			Collect: collect,
			Match:   cfg,
		},
	}
}
