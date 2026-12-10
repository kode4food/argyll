package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

var (
	ErrSchemaNameMismatch = errors.New("schema name in URL differs from name in body")
	ErrListSchemas        = errors.New("failed to list schemas")
	ErrGetSchema          = errors.New("failed to get schema")
	ErrRegisterSchema     = errors.New("failed to register schema")
	ErrUpdateSchema       = errors.New("failed to update schema")
	ErrUnregisterSchema   = errors.New("failed to unregister schema")
)

func (s *Server) listSchemas(c *gin.Context) {
	schemas, err := s.engine.ListSchemas()
	writeValue(c, ErrListSchemas, api.SchemasListResponse{
		Schemas: schemas,
		Count:   len(schemas),
	}, err)
}

func (s *Server) getSchema(c *gin.Context) {
	res, err := s.engine.GetSchema(schemaName(c))
	writeValue(c, ErrGetSchema, res, err)
}

func (s *Server) createSchema(c *gin.Context) {
	sch, ok := bindJSON[*api.Schema](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	err := s.engine.RegisterSchema(sch)
	if writeError(c, writeErrorArgs{
		sentinel: ErrRegisterSchema,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusCreated, api.SchemaResponse{
		Schema:  sch,
		Message: "Schema registered",
	})
}

func (s *Server) updateSchema(c *gin.Context) {
	sch, ok := bindJSON[*api.Schema](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	name := schemaName(c)
	if sch.Name != "" && sch.Name != name {
		writeProblem(c, api.ProblemInvalid, ErrSchemaNameMismatch)
		return
	}
	sch.Name = name
	err := s.engine.UpdateSchema(sch)
	if writeError(c, writeErrorArgs{
		sentinel: ErrUpdateSchema,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusOK, api.SchemaResponse{
		Schema:  sch,
		Message: "Schema updated",
	})
}

func (s *Server) deleteSchema(c *gin.Context) {
	err := s.engine.UnregisterSchema(schemaName(c))
	if writeError(c, writeErrorArgs{
		sentinel: ErrUnregisterSchema,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusOK, api.MessageResponse{
		Message: "Schema unregistered",
	})
}

func schemaName(c *gin.Context) api.Name {
	return api.Name(strings.TrimPrefix(c.Param("name"), "/"))
}
