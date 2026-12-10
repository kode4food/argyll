package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

func TestMetadataGetString(t *testing.T) {
	t.Run("returns value when key exists", func(t *testing.T) {
		meta := api.Metadata{"flow_id": "test-flow"}
		val, ok := meta.GetString[api.FlowID]("flow_id")
		assert.True(t, ok)
		assert.Equal(t, api.FlowID("test-flow"), val)
	})

	t.Run("returns false when key missing", func(t *testing.T) {
		meta := api.Metadata{}
		val, ok := meta.GetString[api.FlowID]("flow_id")
		assert.False(t, ok)
		assert.Equal(t, api.FlowID(""), val)
	})

	t.Run("returns false when value is empty string", func(t *testing.T) {
		meta := api.Metadata{"flow_id": ""}
		val, ok := meta.GetString[api.FlowID]("flow_id")
		assert.False(t, ok)
		assert.Equal(t, api.FlowID(""), val)
	})

	t.Run("converts string to typed string", func(t *testing.T) {
		meta := api.Metadata{"step_id": "test-step"}
		val, ok := meta.GetString[api.StepID]("step_id")
		assert.True(t, ok)
		assert.Equal(t, api.StepID("test-step"), val)
	})

	t.Run("converts typed string to string", func(t *testing.T) {
		meta := api.Metadata{"token": api.Token("tok-1")}
		val, ok := meta.GetString[string]("token")
		assert.True(t, ok)
		assert.Equal(t, "tok-1", val)
	})

	t.Run("returns false for non-string value", func(t *testing.T) {
		meta := api.Metadata{"count": 42}
		val, ok := meta.GetString[api.FlowID]("count")
		assert.False(t, ok)
		assert.Equal(t, api.FlowID(""), val)
	})

	t.Run("handles typed string values", func(t *testing.T) {
		meta := api.Metadata{"parent": api.FlowID("parent-flow")}
		val, ok := meta.GetString[api.FlowID]("parent")
		assert.True(t, ok)
		assert.Equal(t, api.FlowID("parent-flow"), val)
	})

	t.Run("returns false for empty typed string", func(t *testing.T) {
		meta := api.Metadata{"parent": api.FlowID("")}
		val, ok := meta.GetString[api.FlowID]("parent")
		assert.False(t, ok)
		assert.Equal(t, api.FlowID(""), val)
	})
}

func TestMetadataApply(t *testing.T) {
	t.Run("returns receiver when other is empty", func(t *testing.T) {
		base := api.Metadata{"flow_id": "test-flow"}
		applied := base.Apply(nil)
		assert.Equal(t, base, applied)
	})

	t.Run("returns other when receiver is nil", func(t *testing.T) {
		applied := api.Metadata(nil).Apply(api.Metadata{"step_id": "test-step"})
		assert.Equal(t, api.Metadata{"step_id": "test-step"}, applied)
	})

	t.Run("returns merged copy", func(t *testing.T) {
		base := api.Metadata{
			"flow_id": "test-flow",
			"shared":  "base",
		}
		applied := base.Apply(api.Metadata{
			"shared": "override",
			"token":  "abc123",
		})

		assert.Equal(t, api.Metadata{
			"flow_id": "test-flow",
			"shared":  "override",
			"token":   "abc123",
		}, applied)
		assert.Equal(t, "base", base["shared"])
	})
}
