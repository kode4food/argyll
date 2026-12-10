package plan

import "github.com/argyll-systems/argyll/engine/pkg/api"

// planSchemas copies the Catalog schemas of every Attribute name the planned Steps declare, so a
// Flow keeps the schemas it started with
func planSchemas(cat *api.CatalogState, steps api.Steps) api.Schemas {
	var res api.Schemas
	for _, st := range steps {
		for name := range st.Attributes {
			s, ok := cat.Schemas[name]
			if !ok {
				continue
			}
			if res == nil {
				res = api.Schemas{}
			}
			res[name] = s
		}
	}
	return res
}
