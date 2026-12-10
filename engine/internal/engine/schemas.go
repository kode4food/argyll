package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
)

// schemaLoader answers every reference outside the schema document with an error, keeping the first
// one it refused for the compile error
type schemaLoader struct {
	refused string
}

const (
	// schemaURL locates a schema document while it compiles. References resolve within the document
	schemaURL = "urn:argyll:attribute-schema"

	// Each detail names the value a schema rejects by its path, then says what it should be
	constDetail      = "%s value %s"
	defaultDetail    = "%s default %s"
	malformedMessage = "should be valid JSON"
	collectedMessage = "should be a list of values"

	constPointer   = "/attributes/%s/const/value"
	defaultPointer = "/attributes/%s/optional/default"
	fieldPath      = "%s.%s"
	indexPath      = "%s[%s]"
	typeSeparator  = " or "
	listSeparator  = ", "

	// Each message says what a value should be to satisfy one schema keyword
	jsonMessage          = "should be JSON data"
	schemaMessage        = "should fit its schema"
	allOfMessage         = "should fit every part of its schema"
	anyOfMessage         = "should take one of the forms its schema allows"
	oneOfMessage         = "should take exactly one of the forms its schema allows"
	notMessage           = "should take a form its schema allows"
	falseMessage         = "should be left out"
	typeMessage          = "should be of type %s, got %s"
	enumMessage          = "should be one of %s, got %s"
	constMessage         = "should be %s, got %s"
	formatMessage        = "should be a valid %s, got %s"
	minPropertiesMessage = "should have a property count of at least %d, got %d"
	maxPropertiesMessage = "should have a property count of at most %d, got %d"
	minItemsMessage      = "should have an item count of at least %d, got %d"
	maxItemsMessage      = "should have an item count of at most %d, got %d"
	extraItemsMessage    = "should have an item count lower by %d"
	requiredMessage      = "should have %s"
	dependentMessage     = "should have %s alongside %s"
	extraFieldsMessage   = "should leave out %s"
	fieldNameMessage     = "should rename %s"
	uniqueItemsMessage   = "should hold unique items, got a repeat at [%d] and [%d]"
	containsMessage      = "should include an item its schema requires"
	minContainsMessage   = "should include at least %d of the items its schema requires, got %d"
	maxContainsMessage   = "should include at most %d of the items its schema limits, got %d"
	minLengthMessage     = "should have a length of at least %d, got %d"
	maxLengthMessage     = "should have a length of at most %d, got %d"
	patternMessage       = "should match the pattern %s, got %s"
	encodingMessage      = "should be %s encoded"
	mediaTypeMessage     = "should be %s content"
	contentMessage       = "should hold content that fits its schema"
	minimumMessage       = "should be at least %s, got %s"
	maximumMessage       = "should be at most %s, got %s"
	exclusiveMinMessage  = "should be greater than %s, got %s"
	exclusiveMaxMessage  = "should be less than %s, got %s"
	multipleOfMessage    = "should be a multiple of %s, got %s"
)

var (
	ErrSchemaExternalRef = errors.New("schema references an external document")
	ErrSchemaInUse       = api.NewProblemError(
		api.ProblemInUse, "schema rejects a registered step value",
	)
)

// ListSchemas returns every registered Schema, ordered by Attribute name
func (e *Engine) ListSchemas() ([]*api.Schema, error) {
	cat, err := e.GetCatalogState()
	if err != nil {
		return nil, err
	}
	res := make([]*api.Schema, 0, len(cat.Schemas))
	for _, s := range cat.Schemas {
		res = append(res, s)
	}
	slices.SortFunc(res, func(a, b *api.Schema) int {
		return strings.Compare(string(a.Name), string(b.Name))
	})
	return res, nil
}

// GetSchema returns the schema registered for an Attribute name
func (e *Engine) GetSchema(name api.Name) (*api.Schema, error) {
	cat, err := e.GetCatalogState()
	if err != nil {
		return nil, err
	}
	s, ok := cat.Schemas[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", api.ErrSchemaNotFound, name)
	}
	return s, nil
}

// RegisterSchema gives an Attribute name a schema. Registering an equal definition again is a
// no-op, and every registered Step value of the name must conform
func (e *Engine) RegisterSchema(s *api.Schema) error {
	if err := prepareSchema(s); err != nil {
		return err
	}
	return e.catalogTx(func(tx *catalogTx) error {
		cat := tx.ag.Value()
		if old, ok := cat.Schemas[s.Name]; ok {
			if old.Equal(s) {
				return nil
			}
			return fmt.Errorf("%w: %s", api.ErrSchemaExists, s.Name)
		}
		if err := e.checkSchemaConsumers(&cat, s); err != nil {
			return err
		}
		return events.Raise(tx.ag, api.EventTypeSchemaRegistered,
			api.SchemaRegisteredEvent{Schema: s},
		)
	})
}

// UpdateSchema replaces an Attribute name's schema. Every registered Step value of the name must
// conform to the new schema
func (e *Engine) UpdateSchema(s *api.Schema) error {
	if err := prepareSchema(s); err != nil {
		return err
	}
	return e.catalogTx(func(tx *catalogTx) error {
		cat := tx.ag.Value()
		old, ok := cat.Schemas[s.Name]
		if !ok {
			return fmt.Errorf("%w: %s", api.ErrSchemaNotFound, s.Name)
		}
		if old.Equal(s) {
			return nil
		}
		if err := e.checkSchemaConsumers(&cat, s); err != nil {
			return err
		}
		return events.Raise(tx.ag, api.EventTypeSchemaUpdated,
			api.SchemaUpdatedEvent{Schema: s},
		)
	})
}

// UnregisterSchema returns an Attribute name to untyped
func (e *Engine) UnregisterSchema(name api.Name) error {
	return e.catalogTx(func(tx *catalogTx) error {
		if _, ok := tx.ag.Value().Schemas[name]; !ok {
			return fmt.Errorf("%w: %s", api.ErrSchemaNotFound, name)
		}
		return events.Raise(tx.ag, api.EventTypeSchemaUnregistered,
			api.SchemaUnregisteredEvent{Name: name},
		)
	})
}

// Load refuses every external reference, keeping each schema self-contained
func (l *schemaLoader) Load(url string) (any, error) {
	if l.refused == "" {
		l.refused = url
	}
	return nil, fmt.Errorf("%w: %s", ErrSchemaExternalRef, url)
}

// checkSchemaConsumers requires the fixed values and scripts of every registered Step that
// declares the name to fit the schema
func (e *Engine) checkSchemaConsumers(cat *api.CatalogState, s *api.Schema) error {
	schemas := cat.Schemas.Set(s.Name, s)
	for _, sid := range schemaConsumers(cat, s.Name) {
		if err := e.checkStepSchemas(schemas, cat.Steps[sid]); err != nil {
			return fmt.Errorf("%w: step %s: %w", ErrSchemaInUse, sid, err)
		}
	}
	return nil
}

// checkStepSchemas checks a Step's fixed values and scripts against the schemas of its typed
// Attributes
func (e *Engine) checkStepSchemas(schemas api.Schemas, st *api.Step) error {
	compiled := map[api.Name]*jsonschema.Schema{}
	for name := range st.Attributes {
		s, ok := schemas[name]
		if !ok {
			continue
		}
		sch, err := compileSchema(s)
		if err != nil {
			return err
		}
		compiled[name] = sch
	}
	if len(compiled) == 0 {
		return nil
	}
	if err := validateStepValues(compiled, st); err != nil {
		return err
	}
	return e.scripts.CheckSchemas(st, compiled)
}

func prepareSchema(s *api.Schema) error {
	if err := s.Validate(); err != nil {
		return err
	}
	_, err := compileSchema(s)
	return err
}

func compileSchema(s *api.Schema) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(s.Schema))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", api.ErrInvalidSchema, err)
	}
	loader := &schemaLoader{}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(loader)
	if err := c.AddResource(schemaURL, doc); err != nil {
		return nil, fmt.Errorf("%w: %w", api.ErrInvalidSchema, err)
	}
	res, err := c.Compile(schemaURL)
	if err != nil && loader.refused != "" {
		return nil, fmt.Errorf("%w: %w: %s",
			api.ErrInvalidSchema, ErrSchemaExternalRef, loader.refused,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", api.ErrInvalidSchema, err)
	}
	return res, nil
}

// validateStepValues checks the const values and optional defaults of a Step's typed Attributes. A
// default stands in for the collected input, so collect all and some defaults are arrays of values
func validateStepValues(schemas map[api.Name]*jsonschema.Schema, st *api.Step) error {
	for name, sch := range schemas {
		attr := st.Attributes[name]
		tok := escapePointer(string(name))
		args := valueProblemsArgs{
			schema: sch,
			name:   name,
		}
		switch {
		case attr.IsConst():
			args.value = attr.ConstValue()
			args.detail = constDetail
			args.pointer = fmt.Sprintf(constPointer, tok)
		case attr.IsOptional() && attr.OptionalDefault() != "":
			args.value = attr.OptionalDefault()
			args.detail = defaultDetail
			args.pointer = fmt.Sprintf(defaultPointer, tok)
			args.collected = attr.Collect() == api.InputCollectAll ||
				attr.Collect() == api.InputCollectSome
		default:
			continue
		}
		if errs := valueProblems(args); len(errs) > 0 {
			return errs
		}
	}
	return nil
}

type valueProblemsArgs struct {
	schema    *jsonschema.Schema
	name      api.Name
	value     string
	detail    string
	pointer   string
	collected bool
}

// valueProblems lists each way the schema rejects the JSON value at the pointer, in plain words. A
// collected value is an array, and the schema checks each of its items
func valueProblems(args valueProblemsArgs) api.ProblemErrors {
	v, err := jsonschema.UnmarshalJSON(strings.NewReader(args.value))
	if err != nil {
		return api.ProblemErrors{{
			Detail:  fmt.Sprintf(args.detail, args.name, malformedMessage),
			Pointer: args.pointer,
		}}
	}
	values, ok := v.([]any)
	if args.collected && !ok {
		return api.ProblemErrors{{
			Detail:  fmt.Sprintf(args.detail, args.name, collectedMessage),
			Pointer: args.pointer,
		}}
	}
	if !args.collected {
		values = []any{v}
	}
	var res api.ProblemErrors
	for i, item := range values {
		ve, ok := errors.AsType[*jsonschema.ValidationError](args.schema.Validate(item))
		if !ok {
			continue
		}
		var at []string
		if args.collected {
			at = []string{strconv.Itoa(i)}
		}
		for _, cause := range leafCauses(ve) {
			path := valuePath(args.name, v, slices.Concat(at, cause.InstanceLocation))
			res = append(res, api.ProblemError{
				Detail:  fmt.Sprintf(args.detail, path, violationMessage(cause.ErrorKind)),
				Pointer: args.pointer,
			})
		}
	}
	return res
}

// violationMessage says what a value should be to satisfy the schema keyword it violates, and what
// it holds instead
func violationMessage(k jsonschema.ErrorKind) string {
	switch k := k.(type) {
	case *kind.InvalidJsonValue:
		return jsonMessage
	case *kind.AllOf:
		return allOfMessage
	case *kind.AnyOf:
		return anyOfMessage
	case *kind.OneOf:
		if k.Subschemas == nil {
			return anyOfMessage
		}
		return oneOfMessage
	case *kind.Not:
		return notMessage
	case *kind.FalseSchema:
		return falseMessage
	case *kind.Type:
		return fmt.Sprintf(typeMessage, strings.Join(k.Want, typeSeparator), k.Got)
	case *kind.Enum:
		return fmt.Sprintf(enumMessage, jsonList(k.Want), jsonText(k.Got))
	case *kind.Const:
		return fmt.Sprintf(constMessage, jsonText(k.Want), jsonText(k.Got))
	case *kind.Format:
		return fmt.Sprintf(formatMessage, k.Want, jsonText(k.Got))
	case *kind.MinProperties:
		return fmt.Sprintf(minPropertiesMessage, k.Want, k.Got)
	case *kind.MaxProperties:
		return fmt.Sprintf(maxPropertiesMessage, k.Want, k.Got)
	case *kind.MinItems:
		return fmt.Sprintf(minItemsMessage, k.Want, k.Got)
	case *kind.MaxItems:
		return fmt.Sprintf(maxItemsMessage, k.Want, k.Got)
	case *kind.AdditionalItems:
		return fmt.Sprintf(extraItemsMessage, k.Count)
	case *kind.Required:
		return fmt.Sprintf(requiredMessage, strings.Join(k.Missing, listSeparator))
	case *kind.Dependency:
		return fmt.Sprintf(dependentMessage, strings.Join(k.Missing, listSeparator), k.Prop)
	case *kind.DependentRequired:
		return fmt.Sprintf(dependentMessage, strings.Join(k.Missing, listSeparator), k.Prop)
	case *kind.AdditionalProperties:
		return fmt.Sprintf(extraFieldsMessage, strings.Join(k.Properties, listSeparator))
	case *kind.PropertyNames:
		return fmt.Sprintf(fieldNameMessage, k.Property)
	case *kind.UniqueItems:
		return fmt.Sprintf(uniqueItemsMessage, k.Duplicates[0], k.Duplicates[1])
	case *kind.Contains:
		return containsMessage
	case *kind.MinContains:
		return fmt.Sprintf(minContainsMessage, k.Want, len(k.Got))
	case *kind.MaxContains:
		return fmt.Sprintf(maxContainsMessage, k.Want, len(k.Got))
	case *kind.MinLength:
		return fmt.Sprintf(minLengthMessage, k.Want, k.Got)
	case *kind.MaxLength:
		return fmt.Sprintf(maxLengthMessage, k.Want, k.Got)
	case *kind.Pattern:
		return fmt.Sprintf(patternMessage, k.Want, jsonText(k.Got))
	case *kind.ContentEncoding:
		return fmt.Sprintf(encodingMessage, k.Want)
	case *kind.ContentMediaType:
		return fmt.Sprintf(mediaTypeMessage, k.Want)
	case *kind.ContentSchema:
		return contentMessage
	case *kind.Minimum:
		return fmt.Sprintf(minimumMessage, numberText(k.Want), numberText(k.Got))
	case *kind.Maximum:
		return fmt.Sprintf(maximumMessage, numberText(k.Want), numberText(k.Got))
	case *kind.ExclusiveMinimum:
		return fmt.Sprintf(exclusiveMinMessage, numberText(k.Want), numberText(k.Got))
	case *kind.ExclusiveMaximum:
		return fmt.Sprintf(exclusiveMaxMessage, numberText(k.Want), numberText(k.Got))
	case *kind.MultipleOf:
		return fmt.Sprintf(multipleOfMessage, numberText(k.Want), numberText(k.Got))
	default:
		return schemaMessage
	}
}

// leafCauses returns the causes of a schema violation that each say what the value should be,
// looking through the causes that only group others
func leafCauses(ve *jsonschema.ValidationError) []*jsonschema.ValidationError {
	if len(ve.Causes) == 0 || !groupsCauses(ve.ErrorKind) {
		return []*jsonschema.ValidationError{ve}
	}
	var res []*jsonschema.ValidationError
	for _, cause := range ve.Causes {
		res = append(res, leafCauses(cause)...)
	}
	return res
}

func groupsCauses(k jsonschema.ErrorKind) bool {
	switch k.(type) {
	case *kind.Schema, *kind.Group, *kind.Reference, *kind.AllOf:
		return true
	default:
		return false
	}
}

// valuePath names a place in an Attribute's value, with object fields after dots and array items in
// brackets
func valuePath(name api.Name, value any, loc []string) string {
	res := string(name)
	for _, tok := range loc {
		switch n := value.(type) {
		case map[string]any:
			res = fmt.Sprintf(fieldPath, res, tok)
			value = n[tok]
		case []any:
			res = fmt.Sprintf(indexPath, res, tok)
			value = itemAt(n, tok)
		}
	}
	return res
}

func itemAt(items []any, tok string) any {
	if i, err := strconv.Atoi(tok); err == nil && i < len(items) {
		return items[i]
	}
	return nil
}

func numberText(r *big.Rat) string {
	f, _ := r.Float64()
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func jsonText(v any) string {
	if b, err := json.Marshal(v); err == nil {
		return string(b)
	}
	return fmt.Sprint(v)
}

func jsonList(values []any) string {
	res := make([]string, len(values))
	for i, v := range values {
		res[i] = jsonText(v)
	}
	return strings.Join(res, listSeparator)
}

func escapePointer(tok string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(tok)
}

// schemaConsumers returns the registered Steps that declare the Attribute name, ordered by ID
func schemaConsumers(cat *api.CatalogState, name api.Name) []api.StepID {
	var res []api.StepID
	for sid, st := range cat.Steps {
		if _, ok := st.Attributes[name]; ok {
			res = append(res, sid)
		}
	}
	slices.Sort(res)
	return res
}
