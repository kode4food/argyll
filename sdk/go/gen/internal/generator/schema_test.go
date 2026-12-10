package generator_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/sdk/go/gen/internal/generator"
)

func TestOutputSchemas(t *testing.T) {
	assertSchemaFiles(t, "./testdata/schematypes")
}

func TestRecursiveSchema(t *testing.T) {
	assertSchemaFiles(t, "./testdata/schemarecursive")
}

func TestQualifiedSchemaNames(t *testing.T) {
	sch := schemas(t, "./testdata/schemaqualified")
	assert.Len(t, sch, 2)
	if assert.Contains(t, sch, api.Name("urn:acme:billing/order")) {
		assert.JSONEq(t, `{"type":"string"}`, string(sch["urn:acme:billing/order"].Schema))
	}
	if assert.Contains(t, sch, api.Name("urn:acme:billing/total")) {
		assert.JSONEq(t, `{"type":"integer"}`, string(sch["urn:acme:billing/total"].Schema))
	}
}

func TestSchemasField(t *testing.T) {
	src, err := render(t, "./testdata/schematypes")
	assert.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(src), "Schemas: []*api.Schema{"))
}

func TestOutputSchemaDescriptions(t *testing.T) {
	assertSchemaFiles(t, "./testdata/schemadocs")
}

// assertSchemaFiles compares every output Schema the package generates with the JSON file the
// package directory holds for that output name
func assertSchemaFiles(t *testing.T, dir string) {
	t.Helper()
	sch := schemas(t, dir)
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	assert.NoError(t, err)
	assert.Len(t, files, len(sch))

	for _, f := range files {
		want, err := os.ReadFile(f)
		assert.NoError(t, err)
		name := api.Name(strings.TrimSuffix(filepath.Base(f), ".json"))
		if assert.Contains(t, sch, name) {
			assert.JSONEq(t, string(want), string(sch[name].Schema))
		}
	}
}

func schemas(t *testing.T, pattern string) api.Schemas {
	t.Helper()
	pkgs, err := generator.Load(".", pattern)
	assert.NoError(t, err)
	assert.Len(t, pkgs, 1)

	res, err := generator.Schemas(pkgs[0])
	assert.NoError(t, err)
	return res
}
