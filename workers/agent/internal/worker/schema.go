package worker

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

// inliner replaces the internal references of one schema document with the schemas they name.
// active holds the references being resolved, so a cycle widens to any value
type inliner struct {
	root   any
	active map[string]bool
	budget int
}

const (
	// valueSchemaURL locates a schema document while it compiles
	valueSchemaURL = "urn:argyll:value-schema"

	// maxInlinedNodes bounds an inlined schema, since references reused across fields multiply it
	maxInlinedNodes = 10_000
)

var (
	ErrSchemaTooLarge = errors.New("schema too large once references are inlined")
)

func (in *inliner) inline(node any) any {
	in.budget--
	if in.budget < 0 {
		return anySchema()
	}
	switch n := node.(type) {
	case map[string]any:
		if ref, ok := n["$ref"].(string); ok {
			return in.inlineRef(n, ref)
		}
		return in.inlineKeywords(n)
	case []any:
		res := make([]any, len(n))
		for i, v := range n {
			res[i] = in.inline(v)
		}
		return res
	default:
		return node
	}
}

// inlineRef resolves a reference. Keywords beside it apply too, so both join under allOf
func (in *inliner) inlineRef(n map[string]any, ref string) any {
	target, ok := resolvePointer(in.root, ref)
	if !ok || in.active[ref] {
		return anySchema()
	}
	in.active[ref] = true
	resolved := in.inline(target)
	delete(in.active, ref)
	siblings := in.inlineKeywords(n)
	if len(siblings) == 0 {
		return resolved
	}
	return map[string]any{"allOf": []any{resolved, siblings}}
}

// inlineKeywords inlines the keywords of a schema object, leaving out references and definitions
func (in *inliner) inlineKeywords(n map[string]any) map[string]any {
	res := make(map[string]any, len(n))
	for k, v := range n {
		if k != "$ref" && k != "$defs" && k != "definitions" {
			res[k] = in.inline(v)
		}
	}
	return res
}

// inlineSchema decodes a Schema with its internal references inlined, so the result keeps its
// meaning wherever another schema embeds it
func inlineSchema(s *api.Schema) (any, error) {
	var root any
	if err := json.Unmarshal(s.Schema, &root); err != nil {
		return nil, err
	}
	in := &inliner{
		root:   root,
		active: map[string]bool{},
		budget: maxInlinedNodes,
	}
	res := in.inline(root)
	if in.budget < 0 {
		return nil, fmt.Errorf("%w: %s", ErrSchemaTooLarge, s.Name)
	}
	return res, nil
}

func anySchema() map[string]any {
	return map[string]any{}
}

// resolvePointer follows a "#/..." JSON Pointer within the root document
func resolvePointer(root any, ref string) (any, bool) {
	path, ok := strings.CutPrefix(ref, "#")
	if !ok {
		return nil, false
	}
	node := root
	for _, part := range strings.Split(path, "/")[1:] {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		if node, ok = pointerStep(node, part); !ok {
			return nil, false
		}
	}
	return node, true
}

func pointerStep(node any, part string) (any, bool) {
	switch n := node.(type) {
	case map[string]any:
		v, ok := n[part]
		return v, ok
	case []any:
		i, err := strconv.Atoi(part)
		if err != nil || i < 0 || i >= len(n) {
			return nil, false
		}
		return n[i], true
	default:
		return nil, false
	}
}

// inputValueSchema describes the value a Step receives: an array of the Attribute's schema for
// collect all or some, and the schema itself otherwise, including each for_each item
func inputValueSchema(st *api.Step, name api.Name, schemas api.Schemas) (any, error) {
	attr := st.Attributes[name]
	s, ok := schemas[name]
	if !ok || hasSelector(attr) || !(attr.IsConsumer() || attr.IsConst()) {
		return anySchema(), nil
	}
	res, err := inlineSchema(s)
	if err != nil {
		return nil, err
	}
	collect := attr.Collect()
	if attr.IsConsumer() && !attr.ForEach() &&
		(collect == api.InputCollectAll || collect == api.InputCollectSome) {
		return map[string]any{"type": "array", "items": res}, nil
	}
	return res, nil
}

func outputValueSchema(st *api.Step, name api.Name, schemas api.Schemas) (any, error) {
	s, ok := schemas[name]
	if !ok || hasSelector(st.Attributes[name]) {
		return anySchema(), nil
	}
	return inlineSchema(s)
}

// hasSelector reports a mapping selector, which reshapes the value beyond its Attribute's schema
func hasSelector(attr *api.AttributeSpec) bool {
	m := attr.Mapping()
	return m != nil && m.Selector != nil
}

// compileValueSchema compiles the schema as registered, so its references resolve exactly
func compileValueSchema(s *api.Schema) (*jsonschema.Schema, error) {
	res, err := jsonschema.UnmarshalJSON(bytes.NewReader(s.Schema))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	if err := c.AddResource(valueSchemaURL, res); err != nil {
		return nil, err
	}
	return c.Compile(valueSchemaURL)
}

// checkOutputs validates finish arguments against their compiled schemas, describing the first
// mismatch so the model can correct it
func checkOutputs(
	raw json.RawMessage, outputs []api.Name, checks map[api.Name]*jsonschema.Schema,
) string {
	if len(checks) == 0 {
		return ""
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return "Error: arguments must be a JSON object"
	}
	args, _ := doc.(map[string]any)
	for _, name := range outputs {
		sch, ok := checks[name]
		if !ok {
			continue
		}
		if err := sch.Validate(args[string(name)]); err != nil {
			return fmt.Sprintf("Error: output %q violates its schema: %v", name, err)
		}
	}
	return ""
}

// schemasKey distinguishes cached schemas by the plan's Schemas as well as the Step
func schemasKey(stepKey string, schemas api.Schemas) (string, error) {
	if len(schemas) == 0 {
		return stepKey, nil
	}
	data, err := json.Marshal(schemas)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return stepKey + ":" + hex.EncodeToString(sum[:]), nil
}
