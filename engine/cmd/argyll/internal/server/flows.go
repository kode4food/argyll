package server

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/flow"
)

type planner func(api.ExecutionPlanRequest) (*api.ExecutionPlan, error)

const (
	MaxFlowBodyBytes = 1 * 1024 * 1024 // 1 MB
	MaxQueryLimit    = 1000
)

var (
	ErrInvalidLimit        = errors.New("limit out of range")
	ErrInvalidIDPrefix     = errors.New("invalid ID prefix")
	ErrInvalidTags         = errors.New("invalid tags")
	ErrInvalidStatuses     = errors.New("invalid statuses")
	ErrQueryFlows          = errors.New("failed to query flows")
	ErrGetFlow             = errors.New("failed to get flow")
	ErrGetFlowStatus       = errors.New("failed to get flow status")
	ErrGetFlowEvents       = errors.New("failed to get flow events")
	ErrCreateExecutionPlan = errors.New("failed to create execution plan")
	ErrStartFlow           = errors.New("failed to start flow")
)

func (s *Server) queryFlows(c *gin.Context) {
	var req api.QueryFlowsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeProblem(c, api.ProblemInvalid, fmt.Errorf("%w: %w", ErrInvalidJSON, err))
		return
	}

	if req.IDPrefix != "" && api.InvalidIDChars.MatchString(req.IDPrefix) {
		writeProblem(c, api.ProblemInvalid, ErrInvalidIDPrefix)
		return
	}

	if !validQueryLimit(c, req.Limit) {
		return
	}

	if slices.Contains(req.Tags, "") {
		writeProblem(c, api.ProblemInvalid, ErrInvalidTags)
		return
	}

	if !validFlowStatuses(req.Statuses) {
		writeProblem(c, api.ProblemInvalid, ErrInvalidStatuses)
		return
	}

	resp, err := s.engine.QueryFlows(&req)
	writeFlowPage(c, resp, err)
}

func (s *Server) listFlows(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "0"))
	if err != nil {
		limit = -1
	}
	if !validQueryLimit(c, limit) {
		return
	}
	resp, err := s.engine.ListFlows(c.Query("cursor"), limit)
	writeFlowPage(c, resp, err)
}

func validQueryLimit(c *gin.Context, limit int) bool {
	if limit >= 0 && limit <= MaxQueryLimit {
		return true
	}
	writeProblem(c, api.ProblemInvalid,
		fmt.Errorf("%w: must be between 0 and %d", ErrInvalidLimit, MaxQueryLimit),
	)
	return false
}

func writeFlowPage(c *gin.Context, resp *api.QueryFlowsResponse, err error) {
	writeValue(c, ErrQueryFlows, resp, err)
}

func (s *Server) startFlow(c *gin.Context) {
	req, ok := bindJSON[*api.CreateFlowRequest](c, MaxFlowBodyBytes)
	if !ok {
		return
	}

	if err := req.Validate(); err != nil {
		writeProblem(c, api.ProblemInvalid, err)
		return
	}

	pl := s.createPlan(c, req.ExecutionPlanRequest, s.engine.CreatePlan)
	if pl == nil {
		return
	}
	var apps []flow.Applier
	if req.Init != nil {
		apps = append(apps, flow.WithInit(req.Init))
	}
	if len(req.Tags) > 0 {
		apps = append(apps, flow.WithTags(req.Tags))
	}
	err := s.engine.StartPlan(req.ID, pl, apps...)
	if errors.Is(err, api.ErrFlowExists) {
		err = fmt.Errorf("%w: %s", err, req.ID)
	}
	if writeError(c, writeErrorArgs{
		sentinel: ErrStartFlow,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusCreated, api.FlowStartedResponse{
		FlowID: req.ID,
	})
}

func (s *Server) getFlow(c *gin.Context) {
	id := sanitizedParam[api.FlowID](c, "flow_id")
	fl, err := s.engine.GetFlowState(id)
	writeValue(c, ErrGetFlow, fl, flowError(err, id))
}

func (s *Server) getFlowEvents(c *gin.Context) {
	id := sanitizedParam[api.FlowID](c, "flow_id")
	evs, err := s.engine.GetFlowEvents(id)
	if writeError(c, writeErrorArgs{
		sentinel: ErrGetFlowEvents,
		err:      err,
	}) {
		return
	}
	if len(evs) == 0 {
		writeProblem(c, api.ProblemNotFound, fmt.Errorf("%w: %s", api.ErrFlowNotFound, id))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"events": evs,
		"count":  len(evs),
	})
}

func (s *Server) getFlowStatus(c *gin.Context) {
	id := sanitizedParam[api.FlowID](c, "flow_id")
	status, err := s.engine.GetFlowStatus(id)
	writeValue(c, ErrGetFlowStatus, api.FlowStatusResponse{
		ID:     id,
		Status: status,
	}, flowError(err, id))
}

func (s *Server) createPlan(
	c *gin.Context, req api.ExecutionPlanRequest, planner planner,
) *api.ExecutionPlan {
	pl, err := planner(req)
	if errors.Is(err, api.ErrGoalNotFound) || errors.Is(err, api.ErrSpaceNotFound) {
		err = fmt.Errorf("%w: %v", err, req.Goals)
	}
	if writeError(c, writeErrorArgs{
		sentinel: ErrCreateExecutionPlan,
		err:      err,
	}) {
		return nil
	}
	return pl
}

func (s *Server) handlePlanPreview(c *gin.Context) {
	req, ok := bindJSON[*api.ExecutionPlanRequest](c, MaxFlowBodyBytes)
	if !ok {
		return
	}

	if !req.Goals.Valid() {
		writeProblem(c, api.ProblemInvalid, api.ErrGoalsRequired)
		return
	}

	pl := s.createPlan(c, *req, s.engine.PreviewPlan)
	if pl != nil {
		c.JSON(http.StatusOK, pl)
	}
}

func validFlowStatuses(statuses []api.FlowStatus) bool {
	if len(statuses) == 0 {
		return true
	}
	for _, status := range statuses {
		if status != api.FlowActive &&
			status != api.FlowCompleted &&
			status != api.FlowFailed {
			return false
		}
	}
	return true
}

func flowError(err error, id api.FlowID) error {
	if errors.Is(err, api.ErrFlowNotFound) {
		return fmt.Errorf("%w: %s", err, id)
	}
	return err
}
