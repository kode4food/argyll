package api

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/kode4food/argyll/engine/pkg/util"
)

var (
	ErrFlowIDEmpty   = errors.New("flow ID empty")
	ErrFlowIDInvalid = errors.New("flow ID contains invalid characters")
	ErrFlowIDTooLong = errors.New("flow ID too long")
	ErrGoalsRequired = errors.New("at least one goal step is required")
	ErrTooManyGoals  = errors.New("too many goals")
	ErrTooManyInit   = errors.New("too many init keys")
	ErrTooManyTags   = errors.New("too many tags")
)

const (
	MaxFlowIDLen = 256
	MaxGoalCount = 64
	MaxInitKeys  = 128
	MaxTagCount  = 32
)

type (
	// CreateFlowRequest contains parameters for starting a new flow
	CreateFlowRequest struct {
		ExecutionPlanRequest
		ID   FlowID `json:"id"`
		Tags Tags   `json:"tags,omitempty"`
	}

	// ExecutionPlanRequest contains parameters for creating an execution plan
	ExecutionPlanRequest struct {
		Init    InitArgs `json:"init"`
		SpaceID SpaceID  `json:"space_id,omitempty"`
		Goals   Goals    `json:"goals"`
	}

	// FlowStartedResponse is returned when a flow start succeeds
	FlowStartedResponse struct {
		Message string `json:"message"`
		FlowID  FlowID `json:"flow_id"`
	}

	// QueryFlowsRequest contains filter criteria and pagination options
	QueryFlowsRequest struct {
		Tags     Tags         `json:"tags,omitempty"`
		IDPrefix string       `json:"id_prefix,omitempty"`
		Cursor   string       `json:"cursor,omitempty"`
		Statuses []FlowStatus `json:"statuses,omitempty"`
		Limit    int          `json:"limit,omitempty"`
	}

	// QueryFlowsResponse contains a list of flow summaries
	QueryFlowsResponse struct {
		NextCursor string            `json:"next_cursor,omitempty"`
		Flows      []*QueryFlowsItem `json:"flows"`
		Count      int               `json:"count"`
		HasMore    bool              `json:"has_more,omitempty"`
	}

	// QueryFlowsItem provides summary information about a flow
	QueryFlowsItem struct {
		ID        FlowID     `json:"id"`
		Status    FlowStatus `json:"status"`
		Timestamp time.Time  `json:"timestamp"`
		Tags      Tags       `json:"tags,omitempty"`
		Error     string     `json:"error,omitempty"`
	}

	// FlowStatusResponse provides the minimal flow status payload
	FlowStatusResponse struct {
		ID     FlowID     `json:"id"`
		Status FlowStatus `json:"status"`
	}

	// StepRegisteredResponse is returned when a step registration succeeds
	StepRegisteredResponse struct {
		Step    *Step  `json:"step"`
		Message string `json:"message"`
	}

	// StepsListResponse contains a list of registered steps
	StepsListResponse struct {
		Steps []*Step `json:"steps"`
		Count int     `json:"count"`
	}

	// SpaceRegisteredResponse is returned when a space write succeeds
	SpaceRegisteredResponse struct {
		Space   Space  `json:"space"`
		Message string `json:"message"`
	}

	// SpacePreviewResponse contains a normalized Space and selected Step IDs
	SpacePreviewResponse struct {
		Space   Space    `json:"space"`
		StepIDs []StepID `json:"step_ids"`
	}

	// SpacesListResponse contains a list of spaces
	SpacesListResponse struct {
		Spaces []Space `json:"spaces"`
		Count  int     `json:"count"`
	}

	// FeedRegisteredResponse is returned when a Feed write succeeds
	FeedRegisteredResponse struct {
		Feed    *Feed  `json:"feed"`
		Message string `json:"message"`
	}

	// FeedsListResponse contains a list of Feeds
	FeedsListResponse struct {
		Feeds []*Feed `json:"feeds"`
		Count int     `json:"count"`
	}

	// FeedResponse contains a Feed definition and its current value
	FeedResponse struct {
		Feed  *Feed     `json:"feed"`
		State FeedState `json:"state"`
	}

	// SchemaResponse is returned when a Schema write succeeds
	SchemaResponse struct {
		Schema  *Schema `json:"schema"`
		Message string  `json:"message"`
	}

	// SchemasListResponse contains a list of Schemas
	SchemasListResponse struct {
		Schemas []*Schema `json:"schemas"`
		Count   int       `json:"count"`
	}

	// HealthResponse provides service health information
	HealthResponse struct {
		Service string         `json:"service"`
		Details map[string]any `json:"details,omitempty"`
		HealthState
	}

	// MessageResponse contains a simple message string
	MessageResponse struct {
		Message string `json:"message"`
	}

	// ErrorResponse contains error details for failed requests
	ErrorResponse struct {
		Error  string `json:"error"`
		Status int    `json:"status,omitempty"`
	}
)

// Sanitized returns the request, or a copy with its flow ID and every ID it references sanitized
func (r *CreateFlowRequest) Sanitized() *CreateFlowRequest {
	if r == nil {
		return &CreateFlowRequest{}
	}
	req := r.ExecutionPlanRequest.Sanitized()
	id := SanitizeID(r.ID)
	if req == &r.ExecutionPlanRequest && id == r.ID {
		return r
	}
	res := util.MutableCopy(r)
	res.ExecutionPlanRequest = *req
	res.ID = id
	return res
}

// Validate checks that the request has a valid flow ID and at least one goal
func (r *CreateFlowRequest) Validate() error {
	if err := r.validateID(); err != nil {
		return err
	}
	if !r.Goals.Valid() {
		return ErrGoalsRequired
	}
	if len(r.Goals.AllSteps()) > MaxGoalCount {
		return fmt.Errorf("%w: maximum is %d", ErrTooManyGoals, MaxGoalCount)
	}
	if len(r.Init) > MaxInitKeys {
		return fmt.Errorf("%w: maximum is %d", ErrTooManyInit, MaxInitKeys)
	}
	if len(r.Tags) > MaxTagCount {
		return fmt.Errorf("%w: maximum is %d", ErrTooManyTags, MaxTagCount)
	}
	if slices.Contains(r.Tags, "") {
		return ErrTagEmpty
	}
	return nil
}

// Sanitized returns the request, or a copy with its goal and Space IDs sanitized
func (r *ExecutionPlanRequest) Sanitized() *ExecutionPlanRequest {
	if r == nil {
		return &ExecutionPlanRequest{}
	}
	spaceID := SanitizeID(r.SpaceID)
	goals := r.Goals.Sanitized()
	if spaceID == r.SpaceID && goals == &r.Goals {
		return r
	}
	res := util.MutableCopy(r)
	res.SpaceID = spaceID
	res.Goals = *goals
	return res
}

func (r *CreateFlowRequest) validateID() error {
	if r.ID == "" {
		return ErrFlowIDEmpty
	}
	if unsanitized(r.ID) {
		return ErrFlowIDInvalid
	}
	if len(r.ID) > MaxFlowIDLen {
		return fmt.Errorf("%w: maximum is %d", ErrFlowIDTooLong, MaxFlowIDLen)
	}
	return nil
}
