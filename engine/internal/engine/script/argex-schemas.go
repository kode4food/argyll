package script

import (
	"errors"
	"fmt"
	"slices"

	"github.com/kode4food/argex"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/kode4food/argyll/engine/pkg/api"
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
	ErrArgExInput   = errors.New("ArgEx reads its input in a way its schemas reject")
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
			return fmt.Errorf("%w: predicate", err)
		}
	}
	for name, value := range values {
		if err := checkAttributeScripts(st, name, value); err != nil {
			return fmt.Errorf("%w: attribute %q", err, name)
		}
	}
	if st.Type != api.StepTypeScript || !isArgEx(st.Script) {
		return nil
	}
	result, err := argExShape(st, st.Script.Source, work)
	if err != nil {
		return fmt.Errorf("%w: script", err)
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
	if !program.Input().Satisfies(given) {
		return nil, ErrArgExInput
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
			return fmt.Errorf("%w: match", err)
		}
	}
	if !hasSelector(attr) || !isArgEx(attr.Mapping().Selector) {
		return nil
	}
	mapped, _ := st.MappedName(name)
	inputs := map[api.Name]*argex.Shape{mapped: collectedShape(attr, value)}
	if _, err := argExShape(st, attr.Mapping().Selector.Source, inputs); err != nil {
		return fmt.Errorf("%w: selector", err)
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
		if output != nil && !output.Satisfies(c.shape(sch, true)) {
			return fmt.Errorf("%w: output %q", ErrScriptOutput, name)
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
