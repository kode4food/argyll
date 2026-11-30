package engine

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/kode4food/argyll/engine/pkg/api"
	"github.com/kode4food/argyll/engine/pkg/events"
)

// schemaLoader answers every reference outside the schema document with an error, keeping the first
// one it refused for the compile error
type schemaLoader struct {
	refused string
}

// schemaURL locates a schema document while it compiles. References resolve within the document
const schemaURL = "urn:argyll:attribute-schema"

var (
	ErrSchemaExternalRef = errors.New("schema references an external document")
	ErrSchemaRejects     = errors.New("schema rejects value")
	ErrSchemaInUse       = errors.New("schema rejects a registered step value")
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
		if err := checkSchemaConsumers(&cat, s); err != nil {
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
		if err := checkSchemaConsumers(&cat, s); err != nil {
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

func prepareSchema(s *api.Schema) error {
	if err := s.Validate(); err != nil {
		return err
	}
	_, err := compileSchema(s)
	return err
}

// checkSchemaConsumers requires the const values and optional defaults of every registered Step
// that declares the name to conform to the schema
func checkSchemaConsumers(cat *api.CatalogState, s *api.Schema) error {
	schemas := cat.Schemas.Set(s.Name, s)
	for _, sid := range schemaConsumers(cat, s.Name) {
		if err := validateStepValues(schemas, cat.Steps[sid]); err != nil {
			return fmt.Errorf("%w: step %s: %w", ErrSchemaInUse, sid, err)
		}
	}
	return nil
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

// validateStepSchemas checks a Step's fixed values against the Catalog's schemas
func validateStepSchemas(cat *api.CatalogState, st *api.Step) error {
	return validateStepValues(cat.Schemas, st)
}

// validateStepValues checks the const values and optional defaults of a Step's typed Attributes. A
// default stands in for the collected input, so collect all and some defaults are arrays of values
func validateStepValues(schemas api.Schemas, st *api.Step) error {
	for name, attr := range st.Attributes {
		s, ok := schemas[name]
		if !ok {
			continue
		}
		var value string
		var collected bool
		switch {
		case attr.IsConst():
			value = attr.ConstValue()
		case attr.IsOptional() && attr.OptionalDefault() != "":
			value = attr.OptionalDefault()
			collected = attr.Collect() == api.InputCollectAll ||
				attr.Collect() == api.InputCollectSome
		default:
			continue
		}
		if err := validateValue(s, value, collected); err != nil {
			return fmt.Errorf("%w: attribute %q", err, name)
		}
	}
	return nil
}

func validateValue(s *api.Schema, value string, collected bool) error {
	sch, err := compileSchema(s)
	if err != nil {
		return err
	}
	v, err := jsonschema.UnmarshalJSON(strings.NewReader(value))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSchemaRejects, err)
	}
	values, ok := v.([]any)
	if collected && !ok {
		return fmt.Errorf("%w: collected default must be an array", ErrSchemaRejects)
	}
	if !collected {
		values = []any{v}
	}
	for _, item := range values {
		if err := sch.Validate(item); err != nil {
			return fmt.Errorf("%w: %w", ErrSchemaRejects, err)
		}
	}
	return nil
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
