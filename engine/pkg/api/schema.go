package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

type (
	// Schema is the JSON Schema registered for an Attribute name. Names with a Schema are
	// typed, and every other name accepts any JSON value
	Schema struct {
		Name        Name            `json:"name"`
		Description string          `json:"description,omitempty"`
		Schema      json.RawMessage `json:"schema"`
	}

	// Schemas contains the registered schemas by Attribute name
	Schemas = Map[Name, *Schema]
)

var (
	ErrSchemaNameEmpty = errors.New("schema name empty")
	ErrSchemaRequired  = errors.New("schema document required")
	ErrSchemaNotFound  = NewProblemError(ProblemNotFound, "schema not found")
	ErrSchemaExists    = NewProblemError(ProblemExists, "schema exists")
	ErrInvalidSchema   = NewProblemError(ProblemInvalid, "invalid schema")
)

// Validate checks the definition's shape. Compiling the schema itself is left to the engine
func (s *Schema) Validate() error {
	switch {
	case s.Name == "":
		return fmt.Errorf("%w: %w", ErrInvalidSchema, ErrSchemaNameEmpty)
	case len(s.Schema) == 0:
		return fmt.Errorf("%w: %w", ErrInvalidSchema, ErrSchemaRequired)
	case !json.Valid(s.Schema):
		return fmt.Errorf("%w: %w", ErrInvalidSchema, ErrDefaultJSON)
	}
	return nil
}

// Sanitized returns the definition as given, since Attribute names keep their exact spelling
func (s *Schema) Sanitized() *Schema {
	if s == nil {
		return &Schema{}
	}
	return s
}

// Equal returns true if two definitions are equal, comparing schemas as JSON values with their
// numbers spelled exactly
func (s *Schema) Equal(other *Schema) bool {
	if s.Name != other.Name || s.Description != other.Description {
		return false
	}
	a, err := decodeExact(s.Schema)
	if err != nil {
		return false
	}
	b, err := decodeExact(other.Schema)
	return err == nil && reflect.DeepEqual(a, b)
}

// DeclaredSchemas selects the schemas of the Attribute names the Step declares
func (s *Step) DeclaredSchemas(schemas Schemas) Schemas {
	var res Schemas
	for name := range s.Attributes {
		sch, ok := schemas[name]
		if !ok {
			continue
		}
		if res == nil {
			res = Schemas{}
		}
		res[name] = sch
	}
	return res
}

func decodeExact(data json.RawMessage) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var res any
	err := dec.Decode(&res)
	return res, err
}
