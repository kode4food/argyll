package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kode4food/argyll/engine/internal/engine"
	"github.com/kode4food/argyll/engine/pkg/api"
)

var (
	ErrListSchemas      = errors.New("failed to list schemas")
	ErrGetSchema        = errors.New("failed to get schema")
	ErrRegisterSchema   = errors.New("failed to register schema")
	ErrUpdateSchema     = errors.New("failed to update schema")
	ErrUnregisterSchema = errors.New("failed to unregister schema")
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
	if err == nil {
		c.JSON(http.StatusOK, res)
		return
	}
	if errors.Is(err, api.ErrSchemaNotFound) {
		writeSchemaStatus(c, http.StatusNotFound, err)
		return
	}
	writeError(c, writeErrorArgs{
		sentinel: ErrGetSchema,
		err:      err,
	})
}

func (s *Server) createSchema(c *gin.Context) {
	sch, ok := bindJSON[*api.Schema](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	err := s.engine.RegisterSchema(sch)
	if err == nil {
		c.JSON(http.StatusCreated, api.SchemaResponse{
			Schema:  sch,
			Message: "Schema registered",
		})
		return
	}
	if errors.Is(err, api.ErrSchemaExists) || errors.Is(err, engine.ErrSchemaInUse) {
		writeSchemaStatus(c, http.StatusConflict, err)
		return
	}
	if errors.Is(err, api.ErrInvalidSchema) {
		writeSchemaStatus(c, http.StatusBadRequest, err)
		return
	}
	writeError(c, writeErrorArgs{
		sentinel: ErrRegisterSchema,
		err:      err,
	})
}

func (s *Server) updateSchema(c *gin.Context) {
	sch, ok := bindJSON[*api.Schema](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	name := schemaName(c)
	if sch.Name != "" && sch.Name != name {
		c.JSON(http.StatusBadRequest, api.ErrorResponse{
			Error:  "Schema name in URL differs from name in body",
			Status: http.StatusBadRequest,
		})
		return
	}
	sch.Name = name
	err := s.engine.UpdateSchema(sch)
	if err == nil {
		c.JSON(http.StatusOK, api.SchemaResponse{
			Schema:  sch,
			Message: "Schema updated",
		})
		return
	}
	if errors.Is(err, api.ErrSchemaNotFound) {
		writeSchemaStatus(c, http.StatusNotFound, err)
		return
	}
	if errors.Is(err, engine.ErrSchemaInUse) {
		writeSchemaStatus(c, http.StatusConflict, err)
		return
	}
	if errors.Is(err, api.ErrInvalidSchema) {
		writeSchemaStatus(c, http.StatusBadRequest, err)
		return
	}
	writeError(c, writeErrorArgs{
		sentinel: ErrUpdateSchema,
		err:      err,
	})
}

func (s *Server) deleteSchema(c *gin.Context) {
	err := s.engine.UnregisterSchema(schemaName(c))
	if err == nil {
		c.JSON(http.StatusOK, api.MessageResponse{
			Message: "Schema unregistered",
		})
		return
	}
	if errors.Is(err, api.ErrSchemaNotFound) {
		writeSchemaStatus(c, http.StatusNotFound, err)
		return
	}
	writeError(c, writeErrorArgs{
		sentinel: ErrUnregisterSchema,
		err:      err,
	})
}

func writeSchemaStatus(c *gin.Context, status int, err error) {
	c.JSON(status, api.ErrorResponse{
		Error:  err.Error(),
		Status: status,
	})
}

func schemaName(c *gin.Context) api.Name {
	return api.Name(strings.TrimPrefix(c.Param("name"), "/"))
}
