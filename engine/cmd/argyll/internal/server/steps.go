package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

const MaxStepBodyBytes = 512 * 1024 // 512 KB

var (
	ErrInvalidJSON    = errors.New("invalid JSON request")
	ErrStepIDMismatch = errors.New("step ID in URL does not match step ID in body")
	ErrListSteps      = errors.New("failed to list steps")
	ErrRegisterStep   = errors.New("failed to register step")
	ErrUpdateStep     = errors.New("failed to update step")
	ErrUnregisterStep = errors.New("failed to unregister step")
)

func (s *Server) listSteps(c *gin.Context) {
	steps, err := s.engine.ListSteps()
	writeValue(c, ErrListSteps, api.StepsListResponse{
		Steps: steps,
		Count: len(steps),
	}, err)
}

func (s *Server) createStep(c *gin.Context) {
	st, ok := bindJSON[*api.Step](c, MaxStepBodyBytes)
	if !ok {
		return
	}

	err := s.engine.RegisterStep(st)
	if writeError(c, writeErrorArgs{
		sentinel: ErrRegisterStep,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusCreated, api.StepRegisteredResponse{
		Message: "Step registered",
		Step:    st,
	})
}

func (s *Server) getStep(c *gin.Context) {
	sid := sanitizedParam[api.StepID](c, "step_id")

	cat, err := s.engine.GetCatalogState()
	if writeError(c, writeErrorArgs{
		sentinel: ErrGetCatalogState,
		err:      err,
	}) {
		return
	}

	if st, ok := cat.Steps[sid]; ok {
		c.JSON(http.StatusOK, st)
		return
	}
	writeProblem(c, api.ProblemNotFound, fmt.Errorf("%w: %s", api.ErrStepNotFound, sid))
}

func (s *Server) updateStep(c *gin.Context) {
	sid := sanitizedParam[api.StepID](c, "step_id")

	st, ok := bindJSON[*api.Step](c, MaxStepBodyBytes)
	if !ok {
		return
	}

	if st.ID != sid {
		writeProblem(c, api.ProblemInvalid, ErrStepIDMismatch)
		return
	}

	err := s.engine.UpdateStep(st)
	if writeError(c, writeErrorArgs{
		sentinel: ErrUpdateStep,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusOK, api.StepRegisteredResponse{
		Message: "Step updated",
		Step:    st,
	})
}

func (s *Server) deleteStep(c *gin.Context) {
	sid := sanitizedParam[api.StepID](c, "step_id")

	cat, err := s.engine.GetCatalogState()
	if writeError(c, writeErrorArgs{
		sentinel: ErrGetCatalogState,
		err:      err,
	}) {
		return
	}

	if _, ok := cat.Steps[sid]; !ok {
		writeProblem(c, api.ProblemNotFound, fmt.Errorf("%w: %s", api.ErrStepNotFound, sid))
		return
	}

	err = s.engine.UnregisterStep(sid)
	if writeError(c, writeErrorArgs{
		sentinel: ErrUnregisterStep,
		err:      err,
	}) {
		return
	}

	c.JSON(http.StatusOK, api.MessageResponse{
		Message: "Step unregistered",
	})
}
