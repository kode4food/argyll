package engine

import (
	"errors"
	"fmt"
	"maps"
	"sort"

	"github.com/argyll-systems/timebox"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
	"github.com/argyll-systems/argyll/engine/pkg/plan"
	"github.com/argyll-systems/argyll/engine/pkg/util"
)

type healthResolver struct {
	eng      *Engine
	cat      *api.CatalogState
	steps    api.Steps
	base     map[api.StepID]api.HealthState
	cache    map[api.StepID]api.HealthState
	visiting util.Set[api.StepID]
	plans    map[api.StepID]*api.ExecutionPlan
	planErrs map[api.StepID]error
	match    api.Matcher
}

// RefreshStepHealth records externally probed step health, derives script and flow step health from
// it, and persists whatever the engine can determine
func (e *Engine) RefreshStepHealth(probed map[api.StepID]api.HealthState) error {
	cat, err := e.GetCatalogState()
	if err != nil {
		return err
	}

	health := make(map[api.StepID]api.HealthState, len(cat.Steps))
	maps.Copy(health, probed)

	var errs []error
	for sid, st := range cat.Steps {
		if st.Type != api.StepTypeScript {
			continue
		}
		h, err := e.StepHealth(st)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		health[sid] = h
	}

	resolved := e.ResolveHealth(e.Matcher, &cat, health)
	for sid, st := range cat.Steps {
		h, ok := health[sid]
		if st.Type == api.StepTypeFlow {
			h, ok = resolved[sid]
		}
		if !ok {
			continue
		}
		if err := e.UpdateStepHealth(sid, h.Status, h.Error); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// GetStepHealth resolves cluster-wide health for a single registered step
func (e *Engine) GetStepHealth(sid api.StepID) (api.HealthState, error) {
	cat, err := e.GetCatalogState()
	if err != nil {
		return api.HealthState{}, err
	}
	cluster, err := e.GetClusterState()
	if err != nil {
		return api.HealthState{}, err
	}

	merged := e.ResolveHealth(e.Matcher, &cat, MergeNodeHealth(&cluster))
	h, ok := merged[sid]
	if !ok {
		return api.HealthState{}, fmt.Errorf("%w: %s", api.ErrStepNotFound, sid)
	}
	return h, nil
}

// UpdateStepHealth updates the health status of a registered step, used primarily for tracking HTTP
// service availability and script errors
func (e *Engine) UpdateStepHealth(sid api.StepID, health api.HealthStatus, errMsg string) error {
	return e.engStore.Transact(func(t *timebox.Transaction) error {
		return updateStepHealth(
			storeTx{
				Engine:      e,
				Transaction: t,
			}, sid, health, errMsg,
		)
	})
}

// ResolveHealth returns resolved health for all steps, deriving flow step health from all steps
// included in the flow's execution preview
func (e *Engine) ResolveHealth(
	match api.Matcher, cat *api.CatalogState, base map[api.StepID]api.HealthState,
) map[api.StepID]api.HealthState {
	resolver := &healthResolver{
		eng:      e,
		cat:      cat,
		steps:    cat.Steps,
		base:     base,
		cache:    map[api.StepID]api.HealthState{},
		visiting: util.Set[api.StepID]{},
		plans:    map[api.StepID]*api.ExecutionPlan{},
		planErrs: map[api.StepID]error{},
		match:    match,
	}

	resolved := make(map[api.StepID]api.HealthState, len(cat.Steps))
	for sid := range cat.Steps {
		resolved[sid] = resolver.resolve(sid)
	}
	return resolved
}

// MergeNodeHealth reduces per-node step health into a cluster-wide worst-case view while preserving
// stable results
func MergeNodeHealth(cluster *api.ClusterState) map[api.StepID]api.HealthState {
	res := map[api.StepID]api.HealthState{}
	nodes := make([]string, 0, len(cluster.Nodes))
	for id := range cluster.Nodes {
		nodes = append(nodes, string(id))
	}
	sort.Strings(nodes)

	for _, rawNodeID := range nodes {
		nid := api.NodeID(rawNodeID)
		node := cluster.Nodes[nid]
		steps := make([]string, 0, len(node.Health))
		for sid := range node.Health {
			steps = append(steps, string(sid))
		}
		sort.Strings(steps)

		for _, rawStepID := range steps {
			sid := api.StepID(rawStepID)
			res[sid] = mergeHealthState(mergeHealthStateArgs{
				nodeID: nid,
				curr:   res[sid],
				next:   node.Health[sid],
			})
		}
	}

	return res
}

func (e *Engine) canDispatchLocally(sid api.StepID) bool {
	h, ok := e.getLocalHealth(sid)
	if !ok {
		return true
	}

	return h.Status != api.HealthUnhealthy
}

func (e *Engine) loadLocalHealth() error {
	st, err := e.clusterExec.Get(events.ClusterKey)
	if err != nil {
		return err
	}
	st = e.withConfiguredNodes(st)

	node := st.Nodes[e.LocalNodeID()]
	h := map[api.StepID]api.HealthState{}
	maps.Copy(h, node.Health)

	e.healthMu.Lock()
	e.health = h
	e.healthMu.Unlock()
	return nil
}

func (e *Engine) getLocalHealth(sid api.StepID) (api.HealthState, bool) {
	e.healthMu.RLock()
	defer e.healthMu.RUnlock()

	h, ok := e.health[sid]
	return h, ok
}

func (e *Engine) setLocalHealth(sid api.StepID, h api.HealthState) {
	e.healthMu.Lock()
	defer e.healthMu.Unlock()

	e.health[sid] = h
}

func (r *healthResolver) resolve(sid api.StepID) api.HealthState {
	if h, ok := r.cache[sid]; ok {
		return h
	}

	if base, ok := r.base[sid]; ok {
		if base.Status != api.HealthUnknown {
			r.cache[sid] = base
			return base
		}
	}

	step, ok := r.steps[sid]
	if !ok {
		h := api.HealthState{
			Status: api.HealthUnknown,
			Error:  fmt.Sprintf("step not found: %s", sid),
		}
		r.cache[sid] = h
		return h
	}

	if r.visiting.Contains(sid) {
		h := api.HealthState{
			Status: api.HealthUnknown,
			Error:  fmt.Sprintf("flow health cycle at step %s", sid),
		}
		r.cache[sid] = h
		return h
	}

	children, err := r.eng.steps.Children(step)
	if err != nil {
		h := api.HealthState{
			Status: api.HealthUnknown,
			Error:  err.Error(),
		}
		r.cache[sid] = h
		return h
	}
	if children == nil {
		h := r.resolveStepHealth(step, sid)
		r.cache[sid] = h
		return h
	}

	r.visiting.Add(sid)
	defer r.visiting.Remove(sid)

	pl, err := r.previewFlowPlan(sid, children)
	if err != nil {
		h := api.HealthState{
			Status: api.HealthUnknown,
			Error:  fmt.Sprintf("flow preview failed for %s: %v", sid, err),
		}
		r.cache[sid] = h
		return h
	}

	var unknown api.HealthState
	for id := range pl.Steps {
		h := r.resolve(id)
		if h.Status == api.HealthUnhealthy {
			h := flowStepHealth(id, &h)
			r.cache[sid] = h
			return h
		}
		if h.Status == api.HealthUnknown && h.Error != "" &&
			unknown == (api.HealthState{}) {
			unknown = flowStepHealth(id, &h)
		}
	}

	if unknown != (api.HealthState{}) {
		r.cache[sid] = unknown
		return unknown
	}

	healthy := api.HealthState{Status: api.HealthHealthy}
	r.cache[sid] = healthy
	return healthy
}

func (r *healthResolver) resolveStepHealth(st *api.Step, sid api.StepID) api.HealthState {
	if h, ok := r.base[sid]; ok {
		if h.Status != api.HealthUnknown || h.Error != "" {
			return h
		}
	}
	h, err := r.eng.steps.Health(st)
	if err != nil {
		return api.HealthState{
			Status: api.HealthUnknown,
			Error:  err.Error(),
		}
	}
	return h
}

func (r *healthResolver) previewFlowPlan(
	sid api.StepID, children *api.Goals,
) (*api.ExecutionPlan, error) {
	if pl, ok := r.plans[sid]; ok {
		return pl, nil
	}
	if err, ok := r.planErrs[sid]; ok {
		return nil, err
	}

	steps := r.cat.Steps
	st := r.steps[sid]
	if st.Flow != nil && st.Flow.SpaceID != api.NoSpace {
		if _, ok := r.cat.Spaces.Defined[st.Flow.SpaceID]; !ok {
			return nil, fmt.Errorf("%w: %s", api.ErrSpaceNotFound, st.Flow.SpaceID)
		}
		steps = r.cat.SpaceSteps(st.Flow.SpaceID)
	}
	pl, err := plan.Create(&plan.Request{
		Match:   r.match,
		Catalog: *r.cat,
		Steps:   steps,
		Goals:   *children,
		Init:    api.InitArgs{},
	})
	if err != nil {
		r.planErrs[sid] = err
		return nil, err
	}

	r.plans[sid] = pl
	return pl, nil
}

// updateStepHealth records the step's health on the cluster aggregate in tx, so a catalog change
// and the health it implies commit together
func updateStepHealth(tx storeTx, sid api.StepID, health api.HealthStatus, errMsg string) error {
	nid := tx.LocalNodeID()

	_, err := tx.Exec(tx.clusterExec, events.ClusterKey,
		func(st api.ClusterState, ag *ClusterAggregator) error {
			node := st.Nodes[nid]
			if h, ok := node.Health[sid]; ok {
				if h.Status == health && h.Error == errMsg {
					return nil
				}
			}

			ag.OnSuccess(func(api.ClusterState, []*timebox.Event) {
				tx.setLocalHealth(sid, api.HealthState{
					Status: health,
					Error:  errMsg,
				})
			})

			return events.Raise(ag, api.EventTypeStepHealthChanged,
				api.StepHealthChangedEvent{
					NodeID: nid,
					StepID: sid,
					Status: health,
					Error:  errMsg,
				},
			)
		},
	)
	return err
}

func flowStepHealth(sid api.StepID, h *api.HealthState) api.HealthState {
	switch h.Status {
	case api.HealthUnhealthy:
		if h.Error == "" {
			return api.HealthState{
				Status: api.HealthUnhealthy,
				Error:  fmt.Sprintf("step %s unhealthy", sid),
			}
		}
		return api.HealthState{
			Status: api.HealthUnhealthy,
			Error:  fmt.Sprintf("step %s: %s", sid, h.Error),
		}
	case api.HealthUnknown:
		if h.Error == "" {
			return api.HealthState{
				Status: api.HealthUnknown,
				Error:  fmt.Sprintf("step %s health unknown", sid),
			}
		}
		return api.HealthState{
			Status: api.HealthUnknown,
			Error:  fmt.Sprintf("step %s: %s", sid, h.Error),
		}
	default:
		return api.HealthState{Status: api.HealthHealthy}
	}
}

type mergeHealthStateArgs struct {
	nodeID api.NodeID
	curr   api.HealthState
	next   api.HealthState
}

func mergeHealthState(args mergeHealthStateArgs) api.HealthState {
	curr := args.curr
	norm := api.HealthState{
		Status: args.next.Status,
		Error: annotateHealthError(healthErrorArgs{
			nodeID: string(args.nodeID),
			errMsg: args.next.Error,
		}),
	}
	if curr == (api.HealthState{}) {
		return norm
	}

	if healthRank(norm.Status) > healthRank(curr.Status) {
		return norm
	}
	if healthRank(norm.Status) < healthRank(curr.Status) {
		return curr
	}
	if curr.Error == "" && norm.Error != "" {
		return norm
	}
	return curr
}

type healthErrorArgs struct {
	nodeID string
	errMsg string
}

func annotateHealthError(args healthErrorArgs) string {
	if args.errMsg == "" {
		return ""
	}
	return fmt.Sprintf("node %s: %s", args.nodeID, args.errMsg)
}

func healthRank(st api.HealthStatus) int {
	switch st {
	case api.HealthUnhealthy:
		return 2
	case api.HealthUnknown:
		return 1
	default:
		return 0
	}
}
