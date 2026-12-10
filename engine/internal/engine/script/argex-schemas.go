package script

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/argyll-systems/argex"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

type (
	// schemaShapes converts compiled schemas to argex Shapes. Dropping a keyword only widens a
	// shape, so keywords a Shape cannot express are dropped, and references keep recursion
	schemaShapes map[shapeKey]*argex.Shape

	// shapeKey separates a schema's shape from its shape as an optional field
	shapeKey struct {
		schema   *jsonschema.Schema
		optional bool
	}
)

var (
	ErrArgExInput   = errors.New("expression input conflicts with schema")
	ErrScriptOutput = errors.New("script result conflicts with output schema")
)

var jsonKinds = map[string]argex.Kind{
	"null":    argex.KindNull,
	"boolean": argex.KindBool,
	"number":  argex.KindNumber,
	"integer": argex.KindNumber,
	"string":  argex.KindString,
	"array":   argex.KindArray,
	"object":  argex.KindObject,
}

// CheckSchemas rejects a Step whose Argyll Expressions read a typed input, or return a typed
// output, in a way its schema rejects. The schemas are keyed by Attribute name
func (*ArgExEnv) CheckSchemas(st *api.Step, schemas map[api.Name]*jsonschema.Schema) error {
	c := schemaShapes{}
	values := make(map[api.Name]*argex.Shape, len(schemas))
	for name, sch := range schemas {
		values[name] = c.shape(sch, false)
	}
	work := workShapes(st, values)
	if isArgEx(st.Predicate) {
		if _, err := argExShape(st, st.Predicate.Source, work); err != nil {
			return fmt.Errorf("predicate: %w", err)
		}
	}
	for name, value := range values {
		if err := checkAttributeScripts(st, name, value); err != nil {
			return fmt.Errorf("attribute %q %w", name, err)
		}
	}
	if st.Type != api.StepTypeScript || !isArgEx(st.Script) {
		return nil
	}
	result, err := argExShape(st, st.Script.Source, work)
	if err != nil {
		return fmt.Errorf("script: %w", err)
	}
	return checkScriptOutputs(st, schemas, result)
}

// shape returns the shape of values the schema accepts, adding missing for an optional field. A
// reference that leads back to itself before any type widens to any
func (s schemaShapes) shape(sch *jsonschema.Schema, optional bool) *argex.Shape {
	key := shapeKey{
		schema:   sch,
		optional: optional,
	}
	if res, ok := s[key]; ok {
		if res == nil {
			return &argex.Shape{Kind: argex.KindAny}
		}
		return res
	}
	if sch.Types == nil && sch.Ref != nil {
		s[key] = nil
		res := s.shape(sch.Ref, optional)
		s[key] = res
		return res
	}
	res := &argex.Shape{Kind: schemaKind(sch.Types)}
	if optional {
		res.Kind |= argex.KindMissing
	}
	s[key] = res
	if res.Has(argex.KindObject) {
		res.Fields = make(map[string]*argex.Shape, len(sch.Properties))
		for name, prop := range sch.Properties {
			res.Fields[name] = s.shape(prop, !slices.Contains(sch.Required, name))
		}
		res.Closed = sch.AdditionalProperties == false && len(sch.PatternProperties) == 0
	}
	if res.Has(argex.KindArray) && sch.Items2020 != nil && len(sch.PrefixItems) == 0 {
		res.Elem = s.shape(sch.Items2020, false)
	}
	return res
}

// workShapes returns each typed input a Step's scripts read, by mapped name and collect policy.
// Inputs a mapping selector reshapes stay untyped
func workShapes(st *api.Step, values map[api.Name]*argex.Shape) map[api.Name]*argex.Shape {
	res := map[api.Name]*argex.Shape{}
	for name, value := range values {
		attr := st.Attributes[name]
		if !(attr.IsConst() || attr.IsConsumer()) || hasSelector(attr) ||
			attr.Collect() == api.InputCollectNone {
			continue
		}
		shape := value
		if !attr.ForEach() {
			shape = collectedShape(attr, value)
		}
		if attr.IsOptional() {
			shape = withMissing(shape)
		}
		mapped, _ := st.MappedName(name)
		res[mapped] = shape
	}
	return res
}

// argExShape compiles an Argyll Expression and returns its result shape once the input shape it
// needs is satisfied by the inputs, each also given under the bare names the Step derives for it
func argExShape(st *api.Step, src string, inputs map[api.Name]*argex.Shape) (*argex.Shape, error) {
	program, err := compileArgEx(src)
	if err != nil {
		return nil, err
	}
	fields := make(map[string]*argex.Shape, len(inputs))
	for name, shape := range inputs {
		fields[string(name)] = shape
	}
	for _, b := range argExAliases(st) {
		if shape, ok := inputs[api.Name(b.input)]; ok {
			fields[b.name] = shape
		}
	}
	given := &argex.Shape{
		Kind:   argex.KindObject,
		Fields: fields,
	}
	if need := program.Input(); !need.Satisfies(given) {
		return nil, fmt.Errorf("%w: %s", ErrArgExInput, shapeConflict(need, given, ""))
	}
	return program.Output(), nil
}

func checkAttributeScripts(st *api.Step, name api.Name, value *argex.Shape) error {
	attr := st.Attributes[name]
	if !attr.IsConsumer() {
		return nil
	}
	if cfg := attr.Match(); isArgEx(cfg) {
		inputs := map[api.Name]*argex.Shape{MatchValue: value}
		if _, err := argExShape(MatchStep, cfg.Source, inputs); err != nil {
			return fmt.Errorf("match: %w", err)
		}
	}
	if !hasSelector(attr) || !isArgEx(attr.Mapping().Selector) {
		return nil
	}
	mapped, _ := st.MappedName(name)
	inputs := map[api.Name]*argex.Shape{mapped: collectedShape(attr, value)}
	if _, err := argExShape(st, attr.Mapping().Selector.Source, inputs); err != nil {
		return fmt.Errorf("selector: %w", err)
	}
	return nil
}

// checkScriptOutputs requires each typed output that a Script Step result shapes to satisfy its
// schema. An output may be left out, so its schema shape admits missing
func checkScriptOutputs(
	st *api.Step, schemas map[api.Name]*jsonschema.Schema, result *argex.Shape,
) error {
	c := schemaShapes{}
	for name, sch := range schemas {
		attr := st.Attributes[name]
		if !attr.IsOutput() || hasSelector(attr) {
			continue
		}
		mapped, _ := st.MappedName(name)
		output := outputShape(result, mapped)
		if want := c.shape(sch, true); output != nil && !output.Satisfies(want) {
			conflict := shapeConflict(output, want, string(mapped))
			return fmt.Errorf("%w: %s", ErrScriptOutput, conflict)
		}
	}
	return nil
}

// outputShape returns the shape a Script Step result gives the output name, as Outputs splits it,
// or nil when the result shape leaves that output unknown
func outputShape(result *argex.Shape, name api.Name) *argex.Shape {
	switch {
	case result.Is(argex.KindObject):
		return result.Fields[string(name)]

	case result.Known() && !result.Has(argex.KindObject) && name == scriptResult:
		return result

	default:
		return nil
	}
}

// shapeConflict describes the first path where an expression's shape and a schema's shape part,
// given shapes that fail to satisfy each other
func shapeConflict(expr, schema *argex.Shape, path string) string {
	common := shapeKind(expr) & shapeKind(schema)
	if common.Has(argex.KindObject) {
		if res, ok := fieldConflict(expr, schema, path); ok {
			return res
		}
	}
	if common.Has(argex.KindArray) && !expr.Elem.Satisfies(schema.Elem) {
		return shapeConflict(expr.Elem, schema.Elem, path+"[]")
	}
	return fmt.Sprintf("%s is %s in the expression and %s in the schema",
		path, shapeKind(expr), shapeKind(schema))
}

func fieldConflict(expr, schema *argex.Shape, path string) (string, bool) {
	absent := &argex.Shape{Kind: argex.KindMissing}
	for _, name := range slices.Sorted(maps.Keys(expr.Fields)) {
		field := expr.Fields[name]
		other, ok := schema.Fields[name]
		switch {
		case ok && !field.Satisfies(other):
			return shapeConflict(field, other, fieldPath(path, name)), true
		case !ok && schema.Closed && !field.Satisfies(absent):
			return fieldPath(path, name) + " is absent from the schema", true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(schema.Fields)) {
		_, ok := expr.Fields[name]
		if !ok && expr.Closed && !schema.Fields[name].Satisfies(absent) {
			return fieldPath(path, name) + " is required by the schema", true
		}
	}
	return "", false
}

func fieldPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// shapeKind treats a nil Shape and a zero Kind as any, as Satisfies does
func shapeKind(s *argex.Shape) argex.Kind {
	if s == nil || s.Kind == 0 {
		return argex.KindAny
	}
	return s.Kind
}

// collectedShape wraps a value shape in an array for collect all and some
func collectedShape(attr *api.AttributeSpec, value *argex.Shape) *argex.Shape {
	collect := attr.Collect()
	if attr.IsConsumer() && (collect == api.InputCollectAll || collect == api.InputCollectSome) {
		return &argex.Shape{
			Kind: argex.KindArray,
			Elem: value,
		}
	}
	return value
}

func withMissing(shape *argex.Shape) *argex.Shape {
	res := *shape
	res.Kind |= argex.KindMissing
	return &res
}

func schemaKind(types *jsonschema.Types) argex.Kind {
	if types == nil {
		return argex.KindAny
	}
	var res argex.Kind
	for _, t := range types.ToStrings() {
		res |= jsonKinds[t]
	}
	return res
}

func hasSelector(attr *api.AttributeSpec) bool {
	m := attr.Mapping()
	return m != nil && m.Selector != nil
}

func isArgEx(cfg *api.ScriptConfig) bool {
	return cfg != nil && cfg.Language == api.ScriptLangArgyll
}
