package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/argyll-systems/timebox"

	"github.com/argyll-systems/argyll/engine/internal/engine/scheduler"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/events"
)

// lookupMemoized returns the outputs of an earlier successful work item for a memoized Step
// definition and inputs
func (tx *flowTx) lookupMemoized(st *api.Step, inputs api.Args) (api.Args, bool, error) {
	if st.DefaultedHandling() != api.HandlingMemoized {
		return nil, false, nil
	}
	path, err := memoPath(st, inputs, tx.Value().Plan.Schemas)
	if err != nil {
		return nil, false, err
	}
	sched, err := tx.pendingMemo(path)
	if err != nil || sched == nil {
		return nil, false, err
	}
	outputs, err := sched.Message.GetValue[api.Args]()
	if err != nil {
		return nil, false, err
	}
	return outputs, true, nil
}

// applyMemoized succeeds a work item with memoized outputs
func (tx *flowTx) applyMemoized(sid api.StepID, tkn api.Token, outputs api.Args) error {
	if err := tx.checkWorkTransition(sid, tkn, api.WorkSucceeded); err != nil {
		return err
	}
	if err := events.Raise(tx.FlowAggregator, api.EventTypeWorkSucceeded,
		api.WorkSucceededEvent{
			FlowID:  tx.flowID,
			StepID:  sid,
			Token:   tkn,
			Outputs: outputs,
		},
	); err != nil {
		return err
	}
	return tx.settleStep(sid)
}

// recordMemoized retains a memoized Step's first successful outputs for its definition and inputs
// until the Step's memo TTL elapses
func (tx *flowTx) recordMemoized(sid api.StepID, tkn api.Token, outputs api.Args) error {
	fl := tx.Value()
	st := fl.Plan.Steps[sid]
	if st.DefaultedHandling() != api.HandlingMemoized {
		return nil
	}
	ex := fl.Executions[sid]
	path, err := memoPath(st, ex.Inputs.Apply(ex.WorkItems[tkn].Inputs), fl.Plan.Schemas)
	if err != nil {
		return err
	}
	sched, err := tx.pendingMemo(path)
	if err != nil || sched != nil {
		return err
	}
	data, err := json.Marshal(outputs)
	if err != nil {
		return err
	}
	return scheduler.Schedule(tx.storeTx.Transaction, path,
		tx.memoDeadline(st), &timebox.Message{
			AggregateID: events.FlowKey(tx.flowID),
			Type:        memoExpired,
			Data:        data,
		},
	)
}

// pendingMemo returns the unexpired memoized result at path, read within the current transaction so
// its commit is checked against it
func (tx *flowTx) pendingMemo(path []string) (*timebox.Schedule, error) {
	sched, err := scheduler.Load(tx.storeTx.Transaction, path)
	if err != nil || sched == nil || !sched.At.After(tx.Now()) {
		return nil, err
	}
	return sched, nil
}

func (tx *flowTx) memoDeadline(st *api.Step) time.Time {
	ttl := tx.config.Work.MemoTTL
	if st.WorkConfig != nil && st.WorkConfig.MemoTTL > 0 {
		ttl = st.WorkConfig.MemoTTL
	}
	return tx.Now().Add(time.Duration(ttl) * time.Millisecond)
}

// memoPath keys a memoized result by Step and inputs. An agent's schemas shape what its model sees,
// so they key its results too
func memoPath(st *api.Step, inputs api.Args, schemas api.Schemas) ([]string, error) {
	stepKey, err := st.HashKey()
	if err != nil {
		return nil, err
	}
	inputKey, err := inputs.HashKey()
	if err != nil {
		return nil, err
	}
	path := []string{"memo", stepKey, inputKey}
	declared := st.DeclaredSchemas(schemas)
	if st.Type != api.StepTypeAgent || len(declared) == 0 {
		return path, nil
	}
	data, err := json.Marshal(declared)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return append(path, hex.EncodeToString(sum[:])), nil
}
