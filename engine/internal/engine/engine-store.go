package engine

import (
	"time"

	"github.com/argyll-systems/timebox"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
)

// storeTx is a transaction in progress and the Engine running it. Every aggregate joined during
// that transaction is reached through it
type storeTx struct {
	*Engine
	*timebox.Transaction
}

// Now returns the transaction's time, so decisions and the events they raise share one instant
func (tx storeTx) Now() time.Time {
	return tx.Transaction.Now()
}

// GetCatalogState retrieves the current catalog state
func (e *Engine) GetCatalogState() (api.CatalogState, error) {
	return e.catalogExec.Get(events.CatalogKey)
}

// GetClusterState retrieves the current cluster state
func (e *Engine) GetClusterState() (api.ClusterState, error) {
	st, err := e.clusterExec.Get(events.ClusterKey)
	if err != nil {
		return api.ClusterState{}, err
	}
	return e.withConfiguredNodes(st), nil
}

// GetCatalogStateSeq retrieves catalog state and its next event sequence
func (e *Engine) GetCatalogStateSeq() (api.CatalogState, int64, error) {
	var seq int64
	st, err := e.catalogExec.Exec(events.CatalogKey,
		func(_ api.CatalogState, ag *CatalogAggregator) error {
			seq = ag.NextSequence()
			return nil
		},
	)
	return st, seq, err
}

// GetClusterStateSeq retrieves cluster state and its next event sequence
func (e *Engine) GetClusterStateSeq() (api.ClusterState, int64, error) {
	var seq int64
	st, err := e.clusterExec.Exec(events.ClusterKey,
		func(_ api.ClusterState, ag *ClusterAggregator) error {
			seq = ag.NextSequence()
			return nil
		},
	)
	if err != nil {
		return api.ClusterState{}, 0, err
	}
	return e.withConfiguredNodes(st), seq, nil
}

// ListSteps returns all currently registered steps in the engine
func (e *Engine) ListSteps() ([]*api.Step, error) {
	cat, err := e.GetCatalogState()
	if err != nil {
		return nil, err
	}

	var steps []*api.Step
	for _, st := range cat.Steps {
		steps = append(steps, st)
	}

	return steps, nil
}

// GetCatalogEvents retrieves all events for the catalog aggregate
func (e *Engine) GetCatalogEvents() ([]*timebox.Event, error) {
	return e.engStore.GetEvents(events.CatalogKey, 0)
}

// GetClusterEvents retrieves all events for the cluster aggregate
func (e *Engine) GetClusterEvents() ([]*timebox.Event, error) {
	return e.engStore.GetEvents(events.ClusterKey, 0)
}

func (e *Engine) withConfiguredNodes(st api.ClusterState) api.ClusterState {
	st = st.EnsureNode(e.config.NodeID)
	for _, nid := range e.config.Nodes {
		st = st.EnsureNode(nid)
	}
	return st
}
