package generator

import (
	"encoding/json"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/util"
)

type (
	// schemaBuilder spells a Go type as the JSON Schema of the value its codec writes. A struct
	// type that refers to itself moves into $defs, and every other type stays inline
	schemaBuilder struct {
		qualifier types.Qualifier
		active    util.Set[string]
		recursive util.Set[string]
		defs      map[string]any
	}

	jsonSchema = map[string]any
)

const defsPrefix = "#/$defs/"

// fieldOutputSchemas returns the Schema of each output an outputs struct declares
func (g *pkgGen) fieldOutputSchemas(t types.Type) ([]*api.Schema, error) {
	if t == nil {
		return nil, nil
	}
	fields, err := structFields(t.Underlying().(*types.Struct))
	if err != nil {
		return nil, err
	}
	names := make([]string, len(fields))
	ts := make([]types.Type, len(fields))
	for i, f := range fields {
		names[i] = f.attr
		ts[i] = f.Type()
	}
	return g.outputSchemas(names, ts)
}

// outputSchemas returns the Schema of each named output, built from the Go type its codec writes,
// with the type's doc comment as its description
func (g *pkgGen) outputSchemas(names []string, ts []types.Type) ([]*api.Schema, error) {
	res := make([]*api.Schema, 0, len(names))
	for i, n := range names {
		sch := g.schemaOf(ts[i])
		if desc := g.typeDoc(ts[i]); desc != "" {
			sch["description"] = desc
		}
		doc, err := json.Marshal(sch)
		if err != nil {
			return nil, err
		}
		res = append(res, &api.Schema{Name: api.Name(n), Schema: doc})
	}
	return res, nil
}

func (g *pkgGen) schemaOf(t types.Type) jsonSchema {
	b := &schemaBuilder{
		qualifier: types.RelativeTo(g.pkg.Types),
		active:    util.Set[string]{},
		recursive: util.Set[string]{},
		defs:      map[string]any{},
	}
	res := b.build(t)
	if len(b.defs) > 0 {
		res["$defs"] = b.defs
	}
	return res
}

// typeDoc returns the doc comment of the type an output names in this package, reading through a
// pointer to it
func (g *pkgGen) typeDoc(t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() != g.pkg.Types {
		return ""
	}
	for _, f := range g.pkg.Syntax {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, s := range gd.Specs {
				ts := s.(*ast.TypeSpec)
				if g.pkg.TypesInfo.Defs[ts.Name] != named.Obj() {
					continue
				}
				doc := ts.Doc
				if doc == nil && !gd.Lparen.IsValid() {
					doc = gd.Doc
				}
				return strings.TrimSpace(doc.Text())
			}
		}
	}
	return ""
}

func (b *schemaBuilder) build(t types.Type) jsonSchema {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return basicSchema(u)
	case *types.Slice:
		return jsonSchema{"type": "array", "items": b.build(u.Elem())}
	case *types.Pointer:
		return jsonSchema{"anyOf": []any{
			b.build(u.Elem()), jsonSchema{"type": "null"},
		}}
	case *types.Map:
		return jsonSchema{"type": "object", "additionalProperties": b.build(u.Elem())}
	case *types.Struct:
		return b.structSchema(t, u)
	default:
		// the codec pass rejects every other type before any schema is built
		return jsonSchema{}
	}
}

func (b *schemaBuilder) structSchema(t types.Type, u *types.Struct) jsonSchema {
	name := types.TypeString(t, b.qualifier)
	ref := jsonSchema{"$ref": defsPrefix + name}
	if _, ok := b.defs[name]; ok {
		return ref
	}
	if b.active.Contains(name) {
		b.recursive.Add(name)
		return ref
	}
	b.active.Add(name)
	defer b.active.Remove(name)

	// the codec pass already rejected fields that fail here
	fields, _ := structFields(u)
	props := jsonSchema{}
	required := make([]string, 0, len(fields))
	for _, f := range fields {
		attr := resolveInnerName(f)
		props[attr] = b.build(f.Type())
		required = append(required, attr)
	}
	res := jsonSchema{
		"type":                 "object",
		"properties":           props,
		"required":             required,
		"additionalProperties": false,
	}
	if b.recursive.Contains(name) {
		b.defs[name] = res
		return ref
	}
	return res
}

func basicSchema(u *types.Basic) jsonSchema {
	info := u.Info()
	switch {
	case info&types.IsString != 0:
		return jsonSchema{"type": "string"}
	case info&types.IsBoolean != 0:
		return jsonSchema{"type": "boolean"}
	case info&types.IsUnsigned != 0:
		return jsonSchema{"type": "integer", "minimum": 0}
	case info&types.IsInteger != 0:
		return jsonSchema{"type": "integer"}
	default:
		return jsonSchema{"type": "number"}
	}
}
