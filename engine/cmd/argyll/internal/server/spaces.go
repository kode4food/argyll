package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

var (
	ErrSpaceIDMismatch = errors.New("space ID in URL does not match space ID in body")
	ErrListSpaces      = errors.New("failed to list spaces")
	ErrPreviewSpace    = errors.New("failed to preview space")
	ErrRegisterSpace   = errors.New("failed to register space")
	ErrUpdateSpace     = errors.New("failed to update space")
	ErrUnregisterSpace = errors.New("failed to unregister space")
)

func (s *Server) listSpaces(c *gin.Context) {
	spaces, err := s.engine.ListSpaces()
	writeValue(c, ErrListSpaces, api.SpacesListResponse{
		Spaces: spaces,
		Count:  len(spaces),
	}, err)
}

func (s *Server) createSpace(c *gin.Context) {
	body, ok := bindJSON[*api.Space](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	sp := body.Normalize()
	err := s.engine.RegisterSpace(sp)
	if writeError(c, writeErrorArgs{
		sentinel: ErrRegisterSpace,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusCreated, api.SpaceRegisteredResponse{
		Space:   sp,
		Message: "Space registered",
	})
}

func (s *Server) previewSpace(c *gin.Context) {
	sp, ok := bindJSON[*api.Space](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	preview, err := s.engine.PreviewSpace(*sp)
	writeValue(c, ErrPreviewSpace, preview, err)
}

func (s *Server) getSpace(c *gin.Context) {
	cat, err := s.engine.GetCatalogState()
	if writeError(c, writeErrorArgs{
		sentinel: ErrGetCatalogState,
		err:      err,
	}) {
		return
	}
	id := sanitizedParam[api.SpaceID](c, "space_id")
	if sp, ok := cat.Spaces.Defined[id]; ok {
		c.JSON(http.StatusOK, sp)
		return
	}
	writeProblem(c, api.ProblemNotFound, fmt.Errorf("%w: %s", api.ErrSpaceNotFound, id))
}

func (s *Server) listSpaceSteps(c *gin.Context) {
	cat, err := s.engine.GetCatalogState()
	if writeError(c, writeErrorArgs{
		sentinel: ErrGetCatalogState,
		err:      err,
	}) {
		return
	}
	id := sanitizedParam[api.SpaceID](c, "space_id")
	if _, ok := cat.Spaces.Defined[id]; !ok {
		writeProblem(c, api.ProblemNotFound, fmt.Errorf("%w: %s", api.ErrSpaceNotFound, id))
		return
	}
	selected := cat.SpaceSteps(id)
	steps := make([]*api.Step, 0, len(selected))
	for _, st := range selected {
		steps = append(steps, st)
	}
	c.JSON(http.StatusOK, api.StepsListResponse{
		Steps: steps,
		Count: len(steps),
	})
}

func (s *Server) updateSpace(c *gin.Context) {
	body, ok := bindJSON[*api.Space](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	sp := body.Normalize()
	id := sanitizedParam[api.SpaceID](c, "space_id")
	if sp.ID != id {
		writeProblem(c, api.ProblemInvalid, ErrSpaceIDMismatch)
		return
	}
	err := s.engine.UpdateSpace(sp)
	if writeError(c, writeErrorArgs{
		sentinel: ErrUpdateSpace,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusOK, api.SpaceRegisteredResponse{
		Space:   sp,
		Message: "Space updated",
	})
}

func (s *Server) deleteSpace(c *gin.Context) {
	id := sanitizedParam[api.SpaceID](c, "space_id")
	err := s.engine.UnregisterSpace(id)
	if writeError(c, writeErrorArgs{
		sentinel: ErrUnregisterSpace,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusOK, api.MessageResponse{
		Message: "Space unregistered",
	})
}
