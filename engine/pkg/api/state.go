package api

import (
	"maps"
	"slices"
	"time"

	"github.com/argyll-systems/argex"

	"github.com/argyll-systems/argyll/engine/pkg/util"
)

type (
	// FlowStatus represents the current state of a flow
	FlowStatus string

	// StepStatus represents the current state of a step execution
	StepStatus string

	// HealthStatus represents the health of a step service
	HealthStatus string

	// WorkStatus represents the state of a single work item
	WorkStatus string

	// Token uniquely identifies a work item within a step
	Token string

	// CatalogState contains the global step catalog for the cluster
	CatalogState struct {
		LastUpdated time.Time      `json:"last_updated"`
		Steps       Steps          `json:"steps"`
		Spaces      Spaces         `json:"spaces"`
		Feeds       Feeds          `json:"feeds"`
		Attributes  AttributeGraph `json:"attributes"`
		Schemas     Schemas        `json:"schemas"`
	}

	// Spaces contains the defined Spaces and the Steps they select
	Spaces struct {
		Defined  Map[SpaceID, Space]         `json:"defined"`
		Selected Map[SpaceID, Slice[StepID]] `json:"selected"`
	}

	// ClusterState contains the operational state of all nodes in the cluster
	ClusterState struct {
		LastUpdated time.Time              `json:"last_updated"`
		Nodes       Map[NodeID, NodeState] `json:"nodes"`
	}

	// NodeState contains a node's operational state
	NodeState struct {
		LastSeen time.Time                `json:"last_seen"`
		Health   Map[StepID, HealthState] `json:"health"`
	}

	// FeedState is the folded value of one Feed definition version
	FeedState struct {
		LastUpdated time.Time `json:"last_updated"`
		Value       any       `json:"value"`
		ID          FeedID    `json:"id"`
		Version     string    `json:"version"`
	}

	// FlowState contains the complete state of a flow execution
	FlowState struct {
		CreatedAt     time.Time       `json:"created_at"`
		CompletedAt   time.Time       `json:"completed_at"`
		LastUpdated   time.Time       `json:"last_updated"`
		Plan          *ExecutionPlan  `json:"plan"`
		Metadata      Metadata        `json:"metadata,omitempty"`
		Tags          Tags            `json:"tags,omitempty"`
		Attributes    AttributeValues `json:"attributes"`
		Feeds         FeedValues      `json:"feeds,omitempty"`
		Init          Slice[Name]     `json:"init,omitempty"`
		DeactivatedAt time.Time       `json:"deactivated_at"`
		Executions    Executions      `json:"executions"`
		ID            FlowID          `json:"id"`
		Status        FlowStatus      `json:"status"`
		Error         string          `json:"error,omitempty"`
	}

	// Executions contains the execution progress of multiple steps
	Executions = Map[StepID, ExecutionState]

	// AttributeValues contains fulfilled attribute values and their sources
	AttributeValues = Map[Name, Slice[*AttributeValue]]

	// AttributeValue stores an attribute value and which step produced it
	AttributeValue struct {
		SetAt time.Time `json:"set_at"`
		Value any       `json:"value"`
		Step  StepID    `json:"step,omitempty"`
	}

	// ExecutionState contains the state of a step execution
	ExecutionState struct {
		StartedAt   time.Time  `json:"started_at"`
		Completion  Completion `json:"completion"`
		Inputs      Args       `json:"inputs"`
		Outputs     Args       `json:"outputs,omitempty"`
		WorkItems   WorkItems  `json:"work_items,omitempty"`
		Status      StepStatus `json:"status"`
		Error       string     `json:"error,omitempty"`
		Unsatisfied []Name     `json:"unsatisfied,omitempty"`
		Duration    int64      `json:"duration,omitempty"`
	}

	// Completion records when a step reached a terminal state
	Completion struct {
		At  time.Time `json:"at"`
		Seq int64     `json:"seq"`
	}

	// WorkItems contains the state of multiple work items
	WorkItems = Map[Token, WorkState]

	// WorkState contains the state of a single work item
	WorkState struct {
		StartedAt   time.Time  `json:"started_at"`
		CompletedAt time.Time  `json:"completed_at"`
		NextRetryAt time.Time  `json:"next_retry_at"`
		Inputs      Args       `json:"inputs"`
		Outputs     Args       `json:"outputs,omitempty"`
		Usage       Usage      `json:"usage,omitempty"`
		Status      WorkStatus `json:"status"`
		Error       string     `json:"error,omitempty"`
		Callbacks   []string   `json:"callbacks,omitempty"`
		RetryCount  int        `json:"retry_count,omitempty"`
	}

	// Usage measures what work consumed as named numeric dimensions, such as tokens or cost
	Usage map[string]float64

	// HealthState contains the health status of a step service
	HealthState struct {
		Status HealthStatus `json:"status"`
		Error  string       `json:"error,omitempty"`
	}
)

const (
	FlowActive    FlowStatus = "active"
	FlowCompleted FlowStatus = "completed"
	FlowFailed    FlowStatus = "failed"
)

const (
	StepPending   StepStatus = "pending"
	StepActive    StepStatus = "active"
	StepCompleted StepStatus = "completed"
	StepSkipped   StepStatus = "skipped"
	StepFailed    StepStatus = "failed"
)

const (
	WorkPending      WorkStatus = "pending"
	WorkActive       WorkStatus = "active"
	WorkSucceeded    WorkStatus = "succeeded"
	WorkFailed       WorkStatus = "failed"
	WorkNotCompleted WorkStatus = "not_completed"
	WorkCompPending  WorkStatus = "compensate_pending"
	WorkCompensating WorkStatus = "compensating"
	WorkCompensated  WorkStatus = "compensated"
	WorkCompFailed   WorkStatus = "compensate_failed"
)

const (
	HealthHealthy   HealthStatus = "healthy"
	HealthUnhealthy HealthStatus = "unhealthy"
	HealthUnknown   HealthStatus = "unknown"
)

// SetStep returns a new CatalogState with the specified step registered
func (c CatalogState) SetStep(id StepID, st *Step) CatalogState {
	oldStep, exists := c.Steps[id]
	c.Steps = c.Steps.Set(id, st)

	if exists {
		c.Attributes = c.Attributes.RemoveStep(oldStep)
	}

	c.Attributes = c.Attributes.AddStep(st)
	return c
}

// DeleteStep returns a new CatalogState with the specified step removed
func (c CatalogState) DeleteStep(id StepID) CatalogState {
	step, ok := c.Steps[id]
	if !ok {
		return c
	}

	c.Steps = c.Steps.Delete(id)
	c.Attributes = c.Attributes.RemoveStep(step)
	return c
}

// SpaceSteps returns the steps the specified space selects
func (c *CatalogState) SpaceSteps(id SpaceID) Steps {
	selected := c.Spaces.Selected[id]
	res := make(Steps, len(selected))
	for _, sid := range selected {
		if step, ok := c.Steps[sid]; ok {
			res[sid] = step
		}
	}
	return res
}

// SetSpaceSelection returns a new CatalogState with the space's selected steps replaced
func (c CatalogState) SetSpaceSelection(id SpaceID, steps []StepID) CatalogState {
	c.Spaces.Selected = c.Spaces.Selected.Set(id, steps)
	return c
}

// DeleteSpaceSelection returns a new CatalogState with the space's selected steps removed
func (c CatalogState) DeleteSpaceSelection(id SpaceID) CatalogState {
	c.Spaces.Selected = c.Spaces.Selected.Delete(id)
	return c
}

// SetStepSpaces returns a new CatalogState where the step is selected by exactly these spaces
func (c CatalogState) SetStepSpaces(id StepID, spaces []SpaceID) CatalogState {
	next := util.SetOf(spaces...)
	selection := Map[SpaceID, Slice[StepID]]{}
	for spaceID, steps := range c.Spaces.Selected {
		selects := next.Contains(spaceID)
		if selects == slices.Contains(steps, id) {
			selection[spaceID] = steps
			continue
		}
		if selects {
			selection[spaceID] = steps.Append(id)
			continue
		}
		selection[spaceID] = steps.Remove(
			func(stepID StepID) bool { return stepID == id },
		)
	}
	for spaceID := range next {
		if _, ok := selection[spaceID]; !ok {
			selection[spaceID] = []StepID{id}
		}
	}
	c.Spaces.Selected = selection
	return c
}

// SetSpace returns a new CatalogState with the specified space registered
func (c CatalogState) SetSpace(id SpaceID, space Space) CatalogState {
	c.Spaces.Defined = c.Spaces.Defined.Set(id, space)
	return c
}

// DeleteSpace returns a new CatalogState with the specified space removed
func (c CatalogState) DeleteSpace(id SpaceID) CatalogState {
	c.Spaces.Defined = c.Spaces.Defined.Delete(id)
	return c
}

// SetFeed returns a new CatalogState with the specified feed registered
func (c CatalogState) SetFeed(id FeedID, feed *Feed) CatalogState {
	c.Feeds = c.Feeds.Set(id, feed)
	return c
}

// DeleteFeed returns a new CatalogState with the specified feed removed
func (c CatalogState) DeleteFeed(id FeedID) CatalogState {
	c.Feeds = c.Feeds.Delete(id)
	return c
}

// SetSchema returns a new CatalogState with the Attribute name's schema registered
func (c CatalogState) SetSchema(s *Schema) CatalogState {
	c.Schemas = c.Schemas.Set(s.Name, s)
	return c
}

// DeleteSchema returns a new CatalogState with the Attribute name's schema removed
func (c CatalogState) DeleteSchema(name Name) CatalogState {
	c.Schemas = c.Schemas.Delete(name)
	return c
}

// FeedConsumers returns the registered Steps whose Attributes read the Feed
func (c *CatalogState) FeedConsumers(id FeedID) []StepID {
	var res []StepID
	for sid, st := range c.Steps {
		for _, attr := range st.Attributes {
			if attr != nil && attr.IsFeed() && attr.FeedID() == id {
				res = append(res, sid)
				break
			}
		}
	}
	slices.Sort(res)
	return res
}

// SetLastUpdated returns a new CatalogState with the last updated timestamp set
func (c CatalogState) SetLastUpdated(t time.Time) CatalogState {
	c.LastUpdated = t
	return c
}

// SetNode returns a new ClusterState with the specified node updated
func (c ClusterState) SetNode(id NodeID, n NodeState) ClusterState {
	c.Nodes = c.Nodes.Set(id, n)
	return c
}

// EnsureNode returns a new ClusterState with the specified node present
func (c ClusterState) EnsureNode(id NodeID) ClusterState {
	if _, ok := c.Nodes[id]; ok {
		return c
	}
	return c.SetNode(id, NodeState{
		Health: map[StepID]HealthState{},
	})
}

// SetLastUpdated returns a new ClusterState with the last updated timestamp set
func (c ClusterState) SetLastUpdated(t time.Time) ClusterState {
	c.LastUpdated = t
	return c
}

// SetHealth returns a new NodeState with updated health for a given step
func (n NodeState) SetHealth(id StepID, h HealthState) NodeState {
	n.Health = n.Health.Set(id, h)
	return n
}

// SetLastSeen returns a new NodeState with the last seen timestamp set
func (n NodeState) SetLastSeen(t time.Time) NodeState {
	n.LastSeen = t
	return n
}

// SetID returns a new FeedState with the Feed ID set
func (f FeedState) SetID(id FeedID) FeedState {
	f.ID = id
	return f
}

// SetVersion returns a new FeedState with the definition version set
func (f FeedState) SetVersion(version string) FeedState {
	f.Version = version
	return f
}

// SetValue returns a new FeedState with the folded value set
func (f FeedState) SetValue(value any) FeedState {
	f.Value = value
	return f
}

// SetLastUpdated returns a new FeedState with the last updated timestamp set
func (f FeedState) SetLastUpdated(t time.Time) FeedState {
	f.LastUpdated = t
	return f
}

// GetAttributes returns all attribute values as Args
func (f *FlowState) GetAttributes() Args {
	result := make(Args, len(f.Attributes))
	for key, values := range f.Attributes {
		if len(values) > 0 {
			result[key] = values[0].Value
		}
	}
	return result
}

// SetStatus returns a new FlowState with the updated status
func (f FlowState) SetStatus(s FlowStatus) FlowState {
	f.Status = s
	return f
}

// SetAttribute returns a new FlowState with the specified attribute appended
func (f FlowState) SetAttribute(name Name, attr *AttributeValue) FlowState {
	f.Attributes = f.Attributes.Set(name, f.Attributes[name].Append(attr))
	return f
}

func (f *FlowState) FirstAttribute(name Name) (*AttributeValue, bool) {
	values, ok := f.Attributes[name]
	if !ok || len(values) == 0 {
		return nil, false
	}
	return values[0], true
}

func (f *FlowState) LastAttribute(name Name) (*AttributeValue, bool) {
	values, ok := f.Attributes[name]
	if !ok || len(values) == 0 {
		return nil, false
	}
	return values[len(values)-1], true
}

func (f *FlowState) AttributeValues(name Name) []*AttributeValue {
	return f.Attributes[name]
}

// HasInit reports whether the flow's initial state declared this attribute, even with zero values
func (f *FlowState) HasInit(name Name) bool {
	return slices.Contains(f.Init, name)
}

func (f FlowState) SetExecution(id StepID, ex ExecutionState) FlowState {
	f.Executions = f.Executions.Set(id, ex)
	return f
}

// SetCompletedAt returns a new FlowState with the completion timestamp set
func (f FlowState) SetCompletedAt(t time.Time) FlowState {
	f.CompletedAt = t
	return f
}

// SetError returns a new FlowState with the error message set
func (f FlowState) SetError(err string) FlowState {
	f.Error = err
	return f
}

// SetLastUpdated returns a new FlowState with last updated time set
func (f FlowState) SetLastUpdated(t time.Time) FlowState {
	f.LastUpdated = t
	return f
}

// SetDeactivatedAt returns a new FlowState with deactivated time set
func (f FlowState) SetDeactivatedAt(t time.Time) FlowState {
	f.DeactivatedAt = t
	return f
}

// SetStatus returns a new ExecutionState with the updated status
func (e ExecutionState) SetStatus(s StepStatus) ExecutionState {
	e.Status = s
	return e
}

// SetStartedAt returns a new ExecutionState with the start timestamp set
func (e ExecutionState) SetStartedAt(t time.Time) ExecutionState {
	e.StartedAt = t
	return e
}

// SetCompletion returns a new ExecutionState with its completion set
func (e ExecutionState) SetCompletion(c Completion) ExecutionState {
	e.Completion = c
	return e
}

// Within reports whether the completion happened at or before seq
func (c Completion) Within(seq int64) bool {
	return c.Seq <= seq
}

// Latest returns whichever completion happened later in the event order
func (c Completion) Latest(other Completion) Completion {
	if other.Seq > c.Seq {
		return other
	}
	return c
}

// SetInputs returns a new ExecutionState with the input arguments set
func (e ExecutionState) SetInputs(inputs Args) ExecutionState {
	e.Inputs = inputs
	return e
}

// SetUnsatisfied returns a new ExecutionState with unsatisfied input names set
func (e ExecutionState) SetUnsatisfied(inputs []Name) ExecutionState {
	e.Unsatisfied = append([]Name(nil), inputs...)
	return e
}

// SetOutputs returns a new ExecutionState with the output arguments set
func (e ExecutionState) SetOutputs(outputs Args) ExecutionState {
	e.Outputs = outputs
	return e
}

// SetDuration returns a new ExecutionState with the execution duration set
func (e ExecutionState) SetDuration(dur int64) ExecutionState {
	e.Duration = dur
	return e
}

// SetError returns a new ExecutionState with the error message set
func (e ExecutionState) SetError(err string) ExecutionState {
	e.Error = err
	return e
}

// SetWorkItem returns a new ExecutionState with the work item state updated
func (e ExecutionState) SetWorkItem(tkn Token, item WorkState) ExecutionState {
	e.WorkItems = e.WorkItems.Set(tkn, item)
	return e
}

// RemoveWorkItem returns a new ExecutionState with the work item removed
func (e ExecutionState) RemoveWorkItem(tkn Token) ExecutionState {
	e.WorkItems = e.WorkItems.Delete(tkn)
	return e
}

// SetStatus returns a new HealthState with the updated status
func (h HealthState) SetStatus(s HealthStatus) HealthState {
	h.Status = s
	return h
}

// SetError returns a new HealthState with the error message set
func (h HealthState) SetError(err string) HealthState {
	h.Error = err
	return h
}

// SetStatus returns a new WorkState with the updated status
func (w WorkState) SetStatus(s WorkStatus) WorkState {
	w.Status = s
	return w
}

// SetStartedAt returns a new WorkState with the started timestamp set
func (w WorkState) SetStartedAt(t time.Time) WorkState {
	w.StartedAt = t
	return w
}

// SetCompletedAt returns a new WorkState with the completed timestamp set
func (w WorkState) SetCompletedAt(t time.Time) WorkState {
	w.CompletedAt = t
	return w
}

// SetRetryCount returns a new WorkState with the retry count set
func (w WorkState) SetRetryCount(count int) WorkState {
	w.RetryCount = count
	return w
}

// SetNextRetryAt returns a new WorkState with the next retry time set
func (w WorkState) SetNextRetryAt(t time.Time) WorkState {
	w.NextRetryAt = t
	return w
}

// AddCallback preserves earlier attempts' credentials for late callbacks
func (w WorkState) AddCallback(hash string) WorkState {
	if hash != "" {
		w.Callbacks = append(slices.Clip(w.Callbacks), hash)
	}
	return w
}

// SetError returns a new WorkState with the error message set
func (w WorkState) SetError(err string) WorkState {
	w.Error = err
	return w
}

// SetOutputs returns a new WorkState with the outputs set
func (w WorkState) SetOutputs(outputs Args) WorkState {
	w.Outputs = outputs
	return w
}

// SetUsage returns a new WorkState with its usage replaced
func (w WorkState) SetUsage(u Usage) WorkState {
	w.Usage = u
	return w
}

// AddUsage returns a new WorkState with an attempt's usage added to its own
func (w WorkState) AddUsage(u Usage) WorkState {
	w.Usage = w.Usage.Add(u)
	return w
}

// Add sums matching usage dimensions with the same arithmetic as Argyll Expressions
func (u Usage) Add(other Usage) Usage {
	if u == nil {
		return other
	}
	if other == nil {
		return u
	}
	res := maps.Clone(u)
	for k, v := range other {
		if sum, ok := argex.Add(res[k], v); ok {
			res[k] = sum
			continue
		}
		res[k] += v
	}
	return res
}
