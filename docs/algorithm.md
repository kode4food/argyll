# Execution algorithm

This is pseudocode for Argyll's execution algorithm, including planning, flow advancement, input collection, work dispatch, retries, nested flows, compensation, and recovery. It follows the implementation in `engine/internal/engine`, `engine/pkg/policy`, `engine/pkg/plan`, and `engine/pkg/step/builtins`.

## Notation and state

`EMIT` raises an event and immediately applies its reducer to the transaction's aggregate. Read `STATE` again after an emission: earlier references represent earlier versions. `AFTER_COMMIT` registers an external action for the successful attempt. An error aborts the transaction unless the pseudocode explicitly handles it. Assignments below construct local results. Aggregate changes happen through events.

```text
Flow:
    plan, init attributes, executions, metadata, tags
    status = ACTIVE | COMPLETED | FAILED
    createdAt, completedAt, deactivatedAt, error

Step execution:
    status = PENDING | ACTIVE | COMPLETED | FAILED | SKIPPED
    startedAt, completion = { At, Seq }
    frozen inputs, retained outputs, work items, error, unsatisfied inputs

Work item:
    token, per-item inputs, outputs, startedAt, completedAt
    status = PENDING | ACTIVE | SUCCEEDED | FAILED | NOT_COMPLETED
           | COMPENSATING | COMP_PENDING | COMPENSATED | COMP_FAILED
    retryCount, nextRetryAt, error

Attribute value:
    value, producing step, SetAt
    init values have no producing step

Completion:
    At  = timestamp of the step's terminal event
    Seq = sequence of that event within its flow

TERMINAL_STEP(status): status IN {COMPLETED, FAILED, SKIPPED}
COMPLETE_STEP(status): status IN {COMPLETED, SKIPPED}
SUCCEEDED_STEP(status): status = COMPLETED
TERMINAL_FLOW(status): status IN {COMPLETED, FAILED}

WITHIN(completion, seq): completion.Seq <= seq
LATEST(a, b): b IF b.Seq > a.Seq ELSE a

VALID_WORK_TRANSITIONS:
    PENDING       -> ACTIVE | SUCCEEDED | FAILED
    ACTIVE        -> SUCCEEDED | FAILED | NOT_COMPLETED
    NOT_COMPLETED -> PENDING | SUCCEEDED | FAILED
    SUCCEEDED     -> COMPENSATING
    COMPENSATING  -> COMP_PENDING | COMPENSATED | COMP_FAILED
    COMP_PENDING  -> COMPENSATING | COMPENSATED | COMP_FAILED
    FAILED | COMPENSATED | COMP_FAILED -> none
```

Event sequences establish order within an aggregate. A transaction attempt captures one timestamp, used by its decisions and all its events. The timestamp anchors elapsed-time calculations. Init values and the flow-start anchor use sequence zero for collection comparisons. A missing producing execution has a zero completion.

## Transactions and event application

```text
TRANSACT(command):
    REPEAT up to the configured transaction-attempt limit:
        tx.now := store.clock()
        tx.participants := empty
        tx.afterCommit := empty

        run command(tx)
            join each aggregate on first access
            load its snapshot and replay subsequent events
            retain its expected next sequence
            reuse its current transaction state on subsequent access

        atomically append events and associated store changes
            for all participating aggregates

        IF commit succeeded:
            update executor caches
            run successful attempt's AFTER_COMMIT actions
            RETURN
        IF failure is not a version conflict:
            RETURN error
        refresh or invalidate affected cached state

    RETURN retry-limit error

EMIT(type, data):
    event := { type, data, timestamp: tx.now, sequence: nextSequence }
    increment nextSequence
    STATE := REDUCE(STATE, event)
    append event to this aggregate's staged events

REDUCE(flow, event):
    flow_started:
        create ACTIVE flow and PENDING execution for each planned step
        record every init name, including names declared with zero values
        append each init value with SetAt = event.timestamp and no producer
        record the Feed snapshot carried by the event
        set createdAt and lastUpdated
    step_started:
        freeze step inputs and create PENDING work items with assigned tokens
        set step ACTIVE and startedAt
    attribute_set:
        append { value, producing step, SetAt: event.timestamp }
    step_completed | step_failed | step_skipped:
        set terminal step status and event-specific outputs/error/inputs
        set completion = { At: event.timestamp, Seq: event.sequence }
    work_started:
        set work ACTIVE and startedAt, add callback to callbacks
        clear completedAt and nextRetryAt
    work_succeeded | work_failed | work_not_completed:
        record work outcome, outputs/error, and completion timestamp
    work_retry_scheduled:
        set work PENDING, increment retryCount, record nextRetryAt
    comp_started:
        set work COMPENSATING and startedAt, add callback to callbacks
        clear nextRetryAt
    comp_retry_scheduled:
        set work COMP_PENDING, increment retryCount, record nextRetryAt/error
    comp_succeeded | comp_failed:
        set work COMPENSATED or COMP_FAILED and completion/error
    flow_completed | flow_failed:
        set terminal flow status and completedAt
        set error on failure
        the completion event carries the result
        flow state derives attributes
    flow_deactivated:
        set deactivatedAt
    dispatch_deferred:
        preserve execution state
        record the deferred-dispatch fact
```

Reducers update the appropriate timestamps and payload fields. Readiness, optional defaults, and inactivity expiry are computed from the resulting state. Flow transactions advance execution. WebSocket publication notifies subscribers after commit.

## Planning

Sources: [plan.go](../engine/pkg/plan/plan.go), [collect.go](../engine/pkg/policy/collect.go), [match.go](../engine/pkg/policy/match.go).

```text
CREATE_PLAN(request):
    load catalog
    select catalog steps in the requested space, or all steps
    require valid, nonempty goal sets and existing goal step IDs
    build attribute -> provider dependencies
    satisfied := names declared in init, even with zero values
    available := satisfied
    satisfiableSteps := empty

    REPEAT until no progress:
        FOR each candidate step not already satisfiable:
            IF init contains a value for a required collect:NONE input:
                CONTINUE
            IF any required input other than collect:NONE is not available:
                CONTINUE
            add step to satisfiableSteps
            add its output names to available

    visitedAcrossSets := empty
    FOR each goal set, including ELSE sets:
        visited := empty
        FOR each goal in the set: COLLECT_PLAN_STEP(goal)
        add visited to visitedAcrossSets
    visited := visitedAcrossSets

    build plan.steps from included steps
    build provider edges from declared outputs that init leaves undeclared
    build consumer edges for their inputs supplied by init or planned providers
    record missing external required inputs
    classify visited, excluded steps as satisfied, blocked, or missing
    copy the catalog schema of every attribute name the included steps declare

    FOR each included step with child goals:
        reject recursive nesting through an ancestor step
        select the child's configured catalog space
        derive placeholder init names from guaranteed parent-step inputs:
            required, const, meta, and optional inputs with defaults
        recursively build and attach the child's plan

    RETURN plan

COLLECT_PLAN_STEP(step):
    IF already visited: RETURN
    mark visited
    IF a required collect:NONE input has nonempty init values:
        record blocked inputs
        RETURN

    gate := combined required-match status using init values
        init provider state is complete when init declares the name
        a match-evaluation error makes this planning gate UNKNOWN

    FOR each input name:
        IF gate is UNMATCHED and input has no required-match predicate:
            CONTINUE
        IF init satisfies this input:
            mark providers whose outputs are all init-satisfied as visited
            CONTINUE

        providers := catalog providers for this input
        selected := providers whose required inputs are speculatively satisfiable
        IF collect is ALL and selected excludes any provider:
            treat input as having no selected providers
        ELSE:
            mark rejected providers visited for exclusion reporting
            FOR each selected provider:
                mark provider needed
                COLLECT_PLAN_STEP(provider)

        IF input is required and has neither a selected provider nor init:
            NONE never requires an external value
            defer missing-input demand when an unresolved/closed match gate
                permits the step to be skipped without this input
            otherwise record the input as externally required

    include step if another step needs it, or its outputs are not all satisfied

INIT_SATISFIES_INPUT(input):
    RETURN init declares the name, regardless of collect mode or predicate
        an empty list declares that zero values were resolved

OUTPUTS_ALREADY_SATISFIED(step):
    require at least one declared output
    require every output name to be in satisfied
```

An attribute name accepts any JSON value until the catalog registers a JSON Schema for it. A plan copies the schemas of the names its steps declare, including the child plans it precomputes, so a long-lived flow keeps the schemas it started with. The engine checks schemas when steps and schemas are registered, against const values and optional defaults, and passes runtime values through as they arrive. Registration also checks that a step's typed inputs satisfy the input shape each of its Argyll Expressions needs, as argex infers it. Each input takes its schema's shape under its collection policy: an array for `some` and `all`, one item at a time under `for_each`, possibly absent when optional, and any value after an input selector. A `match` script reads one candidate value. A Script Step's result shape must satisfy the schema of each output it produces. Lua scripts, metric selectors, feed folds, and space selectors stay untyped.

The preview planner uses the same traversal: it selects strict providers when any exist, otherwise it includes all candidate providers for that input. A submitted plan validates its external required inputs against the names declared in init before execution.

An init key is a declaration of intent. Its presence states that the listed values, possibly none, are the resolved values for that name. Its absence leaves the name to providers. A declared name is frozen at its init values. `INIT_SATISFIES_INPUT` prunes a declared input's providers from the plan in every collect mode, a match predicate judges the init values alone, and the plan records no provider edge for a declared name, even from a step included for its other outputs.

## Starting a flow

```text
START_FLOW(request):
    validate request
    plan := CREATE_PLAN(request)
    START_PLAN(request.id, plan, request.init, request.tags)

START_PLAN(id, plan, options):
    TRANSACT:
        join flow id
        validate parent metadata and external required init inputs
        IF flow already exists:
            IF original start matches id, goal sets, and init: RETURN
            RETURN flow-already-exists error
        feeds := SNAPSHOT_FEEDS(plan)
        EMIT flow_started(plan, init, feeds, metadata, tags)
        ADVANCE_FLOW()
```

## Collect policy and match gates

Values retain their persisted arrival order. Match predicates filter candidate values without changing that order, whether the input is required or optional. A match error propagates to step preparation, which records step failure. An unmatched required input can close the step entirely. An optional input's filtered values are evaluated by its Collection Policy, and it falls back when that policy is unfulfilled. When init declares the name, an optional `some` or `all` input resolves to its filtered init values, which can be empty.

A `for_each` input is valid only with `collect: all` or `collect: some`: its resolved value is the collected candidate list itself, which step preparation fans out into one work item per element. When init declares the name with zero values, these policies resolve to an empty list and a `for_each` step settles with zero work items, unless a required match gate closes first. A required `first`, `last`, `some`, or `all` input with a match predicate and no matching candidates skips its step, including when init declares an empty list. Optional inputs have no step-level match gate.

```text
INPUT_VALUES(name, input):
    values := STATE.attributes[name]
    IF input has a match predicate:
        RETURN values for which the predicate returns TRUE
    RETURN values

PROVIDER_SUMMARY(name, cutoff = INFINITY):
    IF name has no planned providers:
        RETURN { terminal: TRUE, allSucceeded: TRUE },
               Completion(STATE.createdAt, 0)

    summary := { terminal: TRUE, allSucceeded: TRUE }
    last := zero Completion
    FOR each planned provider:
        execution := STATE.executions[provider]
        terminal := execution exists AND TERMINAL_STEP(execution.status)
                    AND WITHIN(execution.completion, cutoff)
        IF NOT terminal: summary.terminal := FALSE
        IF NOT terminal OR execution.status != COMPLETED
           OR no recorded attribute value came from this provider:
            summary.allSucceeded := FALSE
        IF terminal: last := LATEST(last, execution.completion)
    RETURN summary, last

INPUT_FULFILLED(mode, name, values, providers):
    collected := count(values) > 0 OR init declares name
    FIRST: RETURN count(values) > 0
    LAST:  RETURN count(values) > 0 AND providers.terminal
    SOME:  RETURN collected AND providers.terminal
    ALL:   RETURN collected AND providers.terminal
                   AND providers.allSucceeded
    NONE:  RETURN count(values) = 0 AND providers.terminal

RESOLVE_VALUE(mode, values):
    IF values is empty AND mode is FIRST or LAST: RETURN OMIT
    FIRST: RETURN first value
    LAST:  RETURN last value
    SOME | ALL: RETURN array of values in persisted order, possibly empty
    NONE: RETURN OMIT

MATCH_STATUS(input, candidateValues, providers):
    IF no match predicate: RETURN NOT_GATED
    matched, unmatched := evaluate predicate against all candidateValues
    NONE:
        IF matched is nonempty: RETURN UNMATCHED
        IF providers.terminal: RETURN MATCHED
    LAST:
        IF providers.terminal:
            RETURN MATCHED if matched is nonempty ELSE UNMATCHED
    ALL:
        IF unmatched is nonempty: RETURN UNMATCHED
        IF providers.terminal:
            RETURN MATCHED if matched is nonempty AND providers.allSucceeded
                   ELSE UNMATCHED
    FIRST | SOME:
        IF matched is nonempty: RETURN MATCHED
        IF providers.terminal: RETURN UNMATCHED
    RETURN UNKNOWN

CLOSED_MATCH_INPUTS(step):
    result := empty
    FOR each required input with a match predicate:
        providers := PROVIDER_SUMMARY(input.name)
        IF NOT providers.terminal: CONTINUE
        IF MATCH_STATUS(input, all recorded values, providers) = UNMATCHED:
            append input.name to result
    RETURN sorted result
```

Combined planning match status is UNMATCHED if any gate is unmatched, otherwise UNKNOWN if any is unknown, otherwise MATCHED if any is matched, otherwise NOT_GATED. Runtime closed-match checks wait for terminal providers before using a match gate to skip the step.

## Required readiness and optional decisions

Sources: [step-start.go](../engine/internal/engine/step-start.go), [collect.go](../engine/pkg/policy/collect.go).

```text
REQUIRED_READY_AT(step):
    anchor := Completion(STATE.createdAt, 0)
    FOR each required input:
        values := INPUT_VALUES(input.name, input)
        providers, last := PROVIDER_SUMMARY(input.name)
        IF NOT INPUT_FULFILLED(input.collect, input.name, values, providers):
            RETURN NOT_READY
        IF input.collect = FIRST:
            last := completion of the first matched value's producing step
                or zero Completion for an init value
        anchor := LATEST(anchor, last)
    RETURN anchor

COLLECT_WINDOW(anchorAt, interval, values):
    deadline := anchorAt + interval
    accepted := empty
    FOR each value in persisted order:
        IF value.SetAt >= deadline: BREAK
        append value to accepted
        deadline := MAX(deadline, value.SetAt + interval)
    RETURN accepted, deadline

FULFILLED_AT(mode, accepted, latestProviderAt):
    FIRST: RETURN first accepted value's SetAt
    NONE:  RETURN latestProviderAt
    LAST:  RETURN MAX(last accepted value's SetAt, latestProviderAt)
    SOME | ALL:
        RETURN MAX(all accepted SetAt timestamps, latestProviderAt)

OPTIONAL_DECISION(step, input, anchor, now):
    IF anchor is NOT_READY: RETURN WAIT_WITHOUT_TIMER
    values := INPUT_VALUES(input.name, input)
    IF obtaining values failed: RETURN WAIT_WITHOUT_TIMER

    IF input.deadline = 0:
        accepted := values whose producing execution's completion.Seq
                    is <= anchor.Seq
        providers := PROVIDER_SUMMARY(input.name, anchor.Seq)
        IF INPUT_FULFILLED(input.collect, input.name, accepted, providers):
            RETURN USE(accepted)
        RETURN FALLBACK

    accepted, deadline := COLLECT_WINDOW(anchor.At, input.deadline, values)
    providers, last := PROVIDER_SUMMARY(input.name)
    IF INPUT_FULFILLED(input.collect, input.name, accepted, providers):
        IF FULFILLED_AT(input.collect, accepted, last.At) < deadline:
            RETURN USE(accepted)
    IF providers.terminal OR now >= deadline:
        RETURN FALLBACK
    IF input.collect = NONE AND accepted is nonempty:
        RETURN FALLBACK
    IF input.collect = ALL AND NOT CAN_COLLECT_ALL(input.name):
        RETURN FALLBACK
    RETURN WAIT_UNTIL(deadline)

OPTIONAL_DECIDED(step, input, now):
    anchor := REQUIRED_READY_AT(step)
    IF computing anchor failed: RETURN FALSE
    RETURN OPTIONAL_DECISION(step, input, anchor, now) is USE or FALLBACK
```

For Deadline 0, init values qualify at sequence zero. Provider completion, failure, or skipping after the required anchor cannot establish collection satisfaction at that anchor. In particular, a subsequent unneeded-provider skip cannot turn `collect: none` from FALLBACK into confirmed absence. For a positive interval, only values strictly before expiry extend the window. Provider completion without a value does not extend it. Fallback uses the configured JSON default, or omits the input when no default exists. Neither timeout nor impossible collection uses partial results.

## Goals, reachability, and output demand

Source: [flow-state.go](../engine/internal/engine/flow-state.go).

```text
GOAL_SET_FAILED(goals):
    IF any goal step is FAILED: RETURN TRUE
    RETURN every goal was pruned by a required-match skip

ACTIVE_GOALS():
    RETURN first goal set in the ordered ELSE chain that has not failed
           or NONE if every set failed

START_GOALS():
    RETURN ACTIVE_GOALS().steps, or empty

KEPT_GOALS():
    active := ACTIVE_GOALS()
    IF active is NONE: RETURN all goals from all sets
    IF GOALS_COMPLETE(active.steps): RETURN active.steps
    RETURN all goals in active and its remaining ELSE sets

GOAL_SCOPE(goals):
    walk backwards from goals through every input's planned providers
    RETURN all reachable step IDs, including goals

CAN_COLLECT_ALL(name):
    IF name has no plan edges: RETURN FALSE
    FOR each terminal provider:
        IF it did not complete successfully or has no recorded value:
            RETURN FALSE
    RETURN TRUE

HAS_INPUT_PROVIDER(name):
    IF name has no plan edges: RETURN FALSE
    IF edges have no providers: RETURN init does not declare name
    FOR each provider:
        IF provider is terminal:
            IF COMPLETED and its retained outputs contain name: RETURN TRUE
        ELSE IF CAN_STEP_COMPLETE(provider):
            RETURN TRUE
    RETURN FALSE

CAN_STEP_COMPLETE(step):
    IF plan excludes step as already satisfied: RETURN TRUE
    IF step is terminal: RETURN step.status = COMPLETED
    IF computing closed-match inputs fails: RETURN FALSE
    IF closed-match inputs are nonempty: RETURN TRUE
        // Preparation can intentionally skip this step
    IF any required-match input still has nonterminal providers: RETURN TRUE

    FOR each required input:
        hasValue := HAS_INPUT_VALUE(input.name, input)
        supplied := hasValue OR HAS_INPUT_PROVIDER(input.name)
        declared := init declares input.name
        NONE: possible := NOT hasValue
        ALL:  possible := CAN_COLLECT_ALL(input.name) AND (declared OR supplied)
        SOME: possible := declared OR supplied
        FIRST | LAST: possible := supplied
        IF NOT possible: RETURN FALSE
    RETURN TRUE

GOAL_SET_IMPOSSIBLE(goals):
    RETURN GOAL_SET_FAILED(goals)
        OR any goal not pruned by required match cannot complete

FLOW_FAILED():
    RETURN every goal set is impossible

HAS_INPUT_VALUE(name, input):
    values, error := INPUT_VALUES(name, input)
    RETURN no error AND values is nonempty

NEEDS_OUTPUT(name, scope, now):
    FOR each planned consumer of name:
        IF consumer is not PENDING or not in scope: CONTINUE
        input := consumer's attribute named name
        IF input is absent: CONTINUE
        IF closed-match evaluation succeeds and finds closed inputs: CONTINUE
        IF input is optional AND OPTIONAL_DECIDED(consumer, input, now):
            CONTINUE
        IF init declares name: CONTINUE
        hasValue := HAS_INPUT_VALUE(name, input)
        IF input.collect = ALL AND NOT CAN_COLLECT_ALL(name): CONTINUE
        IF NOT hasValue OR input.collect != FIRST: RETURN TRUE
    RETURN FALSE

OUTPUTS_NEEDED(step, goals, now):
    IF step is itself in goals: RETURN TRUE
    scope := GOAL_SCOPE(goals)
    RETURN any declared output satisfies NEEDS_OUTPUT(name, scope, now)
```

Output demand is shared across consumers: one decided optional does not remove demand from another pending consumer, including a required consumer. Only PENDING executions are eligible for the unused-provider skip.

An init declaration freezes its name at the init values for every collect mode. Consumers of a declared name resolve it from those values alone. When a step that runs for other reasons also outputs a declared name, that output is discarded. Without a required match predicate, an empty init array lets `some` and `all` receive an empty list, while a required `first` or `last` input fails its step. With a required match predicate, an empty init array closes the gate for all four modes and skips the step instead.

## Advancing a flow

Source: [flow-continue.go](../engine/internal/engine/flow-continue.go).

```text
ADVANCE_FLOW():
    SETTLE_PENDING()
    CHECK_TERMINAL()
    COMPENSATE_FLOW()
    START_READY_PENDING_STEPS()
    SCHEDULE_OPTIONAL_TIMEOUTS()

SETTLE_PENDING():
    LOOP:
        FOR each PENDING step:
            IF NOT CAN_STEP_COMPLETE(step):
                collect its currently derivable inputs
                EMIT step_failed(required-input-unavailable or input error)
                RESTART LOOP

        FOR each PENDING step:
            IF NOT OUTPUTS_NEEDED(step, KEPT_GOALS(), tx.now):
                EMIT step_skipped(reason = "outputs not needed")
                RESTART LOOP
        RETURN

CAN_START(step, now):
    IF step is not PENDING: RETURN FALSE
    IF NOT OUTPUTS_NEEDED(step, START_GOALS(), now): RETURN FALSE
    IF closed-match inputs are nonempty OR match evaluation failed:
        RETURN TRUE
        // Preparation records the skip or failure
    anchor := REQUIRED_READY_AT(step)
    IF computing anchor failed: RETURN TRUE
    IF anchor is NOT_READY: RETURN FALSE
    RETURN every optional input's decision is USE or FALLBACK

START_READY_PENDING_STEPS():
    WHILE flow is not terminal:
        ready := PENDING step IDs satisfying CAN_START(step, tx.now)
                 sorted by step ID
        IF ready is empty: RETURN
        FOR each step in ready:
            read current STATE
            IF flow is terminal: RETURN
            IF step is no longer PENDING: CONTINUE
            PREPARE_STEP(step)
```

Unreachable-step failures are exhausted before each unused-step skip. Inline completion and intentional skipping call `ADVANCE_FLOW` again inside the same transaction, using fresh aggregate state.

## Preparing a step and freezing inputs

```text
COLLECT_STEP_INPUTS(step):
    anchor := REQUIRED_READY_AT(step)
    result := empty arguments
    FOR each attribute:
        IF const:
            result[name] := parsed JSON constant, or null if invalid JSON
            CONTINUE
        IF not an input: CONTINUE

        IF optional:
            decision := OPTIONAL_DECISION(step, input, anchor, tx.now)
            IF decision is waiting: CONTINUE
            IF decision = FALLBACK:
                IF configured default exists:
                    value := parsed JSON default, or null if invalid JSON
                    map value and store under the handler argument name
                CONTINUE
            values := decision.values
        ELSE:
            values := INPUT_VALUES(name, input)

        value := RESOLVE_VALUE(input.collect, values)
        IF value is not OMIT:
            apply input mapping
            on mapping failure retain original value
            store under the handler argument name
    RETURN result

PREPARE_STEP(step):
    require current execution is PENDING
    closed := CLOSED_MATCH_INPUTS(step)
    IF match evaluation failed:
        EMIT step_failed(predicate error)
        ADVANCE_FLOW()
        RETURN

    inputs := COLLECT_STEP_INPUTS(step)
    IF collection failed:
        EMIT step_failed(input/predicate error)
        ADVANCE_FLOW()
        RETURN
    IF closed is nonempty:
        EMIT step_skipped(required-match reason, inputs, closed)
        DELIVER_METRICS(step, SKIPPED)
        ADVANCE_FLOW()
        RETURN
    items := COMPUTE_WORK_ITEMS(step, inputs)
    FOR each item:
        evaluate step predicate on inputs overlaid with item inputs
        IF predicate errors:
            EMIT step_failed(predicate error, inputs)
            ADVANCE_FLOW()
            RETURN
        IF predicate is FALSE: exclude item
        ELSE: assign a fresh work token
    IF items had candidates and every candidate was excluded:
        EMIT step_skipped(predicate-false reason, inputs)
        DELIVER_METRICS(step, SKIPPED)
        ADVANCE_FLOW()
        RETURN
    EMIT step_started(inputs, items)
    CONTINUE_STEP_WORK(step)

COMPUTE_WORK_ITEMS(step, inputs):
    arrays := array-valued inputs marked for_each, under mapped argument names
    ignore values that cannot be converted to arrays
    IF arrays is empty: RETURN one item with no per-item overrides
    validate Cartesian product size does not overflow
    IF any selected array is empty: RETURN no items
    RETURN Cartesian product of arrays as per-item input overrides
```

The predicate is evaluated once per candidate Work Item after expansion. Without `for_each`, the single candidate receives the collected inputs unchanged. With `for_each`, each candidate receives its elements overlaid on those inputs. If every candidate is rejected, the Step is skipped. An empty work-item product has no candidates to evaluate and completes without work. `step_started` freezes the consumer's inputs and accepted work items. Dispatch, retries, and recovery do not re-evaluate predicates.

## Work dispatch and invocation

Sources: [work-start.go](../engine/internal/engine/work-start.go), [step-dispatch.go](../engine/internal/engine/step-dispatch.go), [builtins](../engine/pkg/step/builtins).

```text
CONTINUE_STEP_WORK(step):
    started := START_PENDING_WORK(step)
    IF started is nonempty:
        IF step is not a nested flow:
            AFTER_COMMIT invoke started non-inline work items concurrently
    ELSE IF execution has no work items:
        SETTLE_STEP(step)

START_PENDING_WORK(step):
    require step ACTIVE
    limit := configured parallelism, default 1
    canDispatch := local health is unknown or is not UNHEALTHY
    started := empty

    FOR each work token in sorted order:
        read current execution
        IF execution is no longer ACTIVE or active item count >= limit: BREAK
        IF item is not PENDING or its nextRetryAt > tx.now: CONTINUE
        inputs := frozen step inputs overlaid with item inputs
        IF handling is memoized and MEMO_LOOKUP(step, inputs) finds outputs:
            EMIT work_succeeded(memoized outputs)
            SETTLE_STEP(step)
            RETURN started
        IF NOT canDispatch: CONTINUE

        START_WORK_ITEM(step, token, inputs)
        add current work item to started

    IF local dispatch is unavailable and due pending work has capacity:
        EMIT dispatch_deferred
        schedule keyed dispatch wakeup after local dispatch backoff
    RETURN started

START_WORK_ITEM(step, token, inputs):
    validate work transition to ACTIVE
    for an Agent or async HTTP invocation, generate a command-local secret and compute its hash
    EMIT work_started(token, inputs, optional callback hash)
    IF handler is inline:
        invoke handler inside this transaction
        handler completion/failure joins this transaction
        RETURN
    schedule attempt deadline if applicable
    IF step is a nested flow:
        START_CHILD_FLOW(step, token, inputs)

INVOKE_WORK_ITEM(step, token):
    inputs := frozen step inputs overlaid with work-item inputs
    invoke registered handler with flow/step IDs, token, and metadata
    IF handler returns an error: SETTLE_HANDLER_ERROR(error)

HTTP_INVOKE(step, token, inputs):
    construct metadata, work token, and callback URL (carrying the attempt's secret) for
        async invocation
    inject declared meta attributes into handler arguments
    resolve endpoint placeholders
    encode arguments and metadata
    send configured HTTP method with configured/default request timeout
    transport/read failures or a retryable HTTP status => NOT_COMPLETED error
    a permanent HTTP status => permanent failure
    decode successful response as output arguments
    IF asynchronous: wait for callback or attempt deadline
    ELSE: COMPLETE_WORK(outputs)

AGENT_INVOKE(step, token, inputs):
    worker := the worker serving step's provider, else the worker serving any provider
    IF no worker: permanent failure
    POST the Agent Step definition, resolved inputs, and effective timeout
        with metadata headers and callback URL
    transport/read failures or a retryable HTTP status => NOT_COMPLETED error
    a permanent HTTP status => permanent failure
    wait for the agent report callback or attempt deadline

SCRIPT_INVOKE(step, token, inputs):
    compile script, inject meta arguments, evaluate inline
    report compilation/evaluation failure and update handler health
    on success COMPLETE_WORK(outputs) and mark handler healthy

SETTLE_HANDLER_ERROR(error):
    IF invalid work transition: ignore stale/duplicate settlement
    ELSE IF error is retryable NOT_COMPLETED: RETRY_WORK(error)
    ELSE: FAIL_WORK(error)

ON_DISPATCH_WAKEUP(step):
    IF flow missing, terminal, deactivated, or step not ACTIVE: RETURN
    IF due pending work has capacity but local health prevents dispatch:
        ask scheduler to retry this delivery
    ELSE:
        start eligible pending work and invoke it after commit
```

The engine uses the Flow ID, Step ID, and work token to locate the work item. It checks the callback secret against the hashes recorded for the requested phase, invocation or compensation. A late callback from an earlier attempt in the same phase can still settle the work item. The Raft leader, or a standalone node, rejects a callback that names an unknown Flow, execution, work item, or secret. A follower answers such a callback with 503, since it may still be applying that work item, and the caller retries.

An invocation callback completes the work item with its outputs. A problem with a retryable status schedules a retry. A permanent problem fails the work item. Agent callbacks send a JSON envelope with either `outputs` or `problem` and the attempt's `usage`. The engine acknowledges stale invocation transitions as duplicates.

Each settlement carries the usage its attempt reported. `work_succeeded`, `work_failed`, and `work_not_completed` record it, and applying each adds it to the work item's usage, so failed attempts count. A duplicate report fails the transition check and is never counted twice.

## Work settlement and retained outputs

Sources: [work-stop.go](../engine/internal/engine/work-stop.go), [work-memo.go](../engine/internal/engine/work-memo.go), [step-stop.go](../engine/internal/engine/step-stop.go), [work-items.go](../engine/internal/engine/work-items.go).

```text
COMPLETE_WORK(step, token, outputs, optional usage):
    TRANSACT or reuse the current inline/parent-child transaction:
        validate work transition to SUCCEEDED
        IF handling is memoized and MEMO_LOOKUP(step, item inputs) misses:
            schedule keyed memo_expired task carrying raw outputs at MEMO_DEADLINE(step)
        EMIT work_succeeded(token, raw outputs, usage)
        SETTLE_STEP(step)

FAIL_WORK(step, token, error, optional usage):
    validate work transition to FAILED
    EMIT work_failed(token, error, usage)
    SETTLE_STEP(step)

RETRY_WORK(step, token, error, optional usage):
    validate work transition to NOT_COMPLETED
    EMIT work_not_completed(token, error, usage)
    IF flow is terminal:
        MAYBE_DEACTIVATE()
        RETURN
    IF step is not ACTIVE: RETURN
    SCHEDULE_RETRY(step, token)
    CONTINUE_STEP_WORK(step)
    SETTLE_STEP(step)

SETTLE_STEP(step):
    settled := FALSE
    IF step is ACTIVE:
        settled := CHECK_STEP_COMPLETION(step) settled the step
    read current STATE
    IF step is FAILED:
        start compensation for any newly succeeded work items if supported
    IF flow is terminal:
        MAYBE_DEACTIVATE()
        RETURN
    IF settled:
        ADVANCE_FLOW()
    ELSE IF step is ACTIVE:
        CONTINUE_STEP_WORK(step)

CHECK_STEP_COMPLETION(step):
    require step ACTIVE
    IF any work item is FAILED:
        EMIT step_failed(first available failure reason, or generic failure)
        DELIVER_METRICS(step, FAILED)
        RETURN SETTLED
    IF any item is PENDING, ACTIVE, or NOT_COMPLETED:
        RETURN UNSETTLED

    outputs := COLLECT_STEP_OUTPUTS(step) with STEP_METRICS(step, COMPLETED)
    IF step is itself a kept goal:
        retain outputs whose name init leaves undeclared
    ELSE:
        retain only declared outputs for which
            NEEDS_OUTPUT(name, GOAL_SCOPE(KEPT_GOALS()), tx.now) is TRUE
    FOR each retained declared output:
        EMIT attribute_set(step, name, value)
    EMIT step_completed(retained outputs,
                        duration = MAX(0, tx.now - step.startedAt))
    FOLD_COMPLETED_FEEDS(step, outputs)
    RETURN SETTLED

COLLECT_STEP_OUTPUTS(step):
    succeeded := work items with status SUCCEEDED
    IF count = 0: RETURN no outputs
    IF count = 1: raw := that item's outputs
    ELSE:
        FOR each output of each succeeded item:
            append an object containing that output and the item's
                for_each argument values to an array for the output name
        raw := resulting arrays by output name
    map declared outputs from raw using output mappings or handler names
    omit absent outputs and failed output mappings
    RETURN mapped outputs
```

Raw work outputs remain recorded by `work_succeeded`. The filtered output set becomes both the step's outputs and its `attribute_set` events. A value needed only by decided optional consumers can therefore remain in work history without becoming a flow attribute. Goal-step outputs are retained except for names declared in init. Late outcomes can settle already-running work after flow failure, but cannot restart terminal steps or change frozen inputs.

### Memoization

```text
MEMO_LOOKUP(step, inputs):
    key := step hash + input hash
    load the pending memo_expired task for key in the current transaction
    IF there is none or its deadline has passed: RETURN MISS
    RETURN its raw outputs

MEMO_DEADLINE(step):
    ttl := the step's memo TTL, or the engine's MEMO_TTL when it is 0
    RETURN now + ttl
```

A memoized result is the pending `memo_expired` task for a step definition and input set. The first recorded success wins, because the commit is checked against the task the transaction read, and its delivery at the memo TTL removes it. The memo TTL is the step's `work_config.memo_ttl`, defaulted from the engine's `MEMO_TTL`.

## Work retries and attempt deadlines

```text
RESOLVE_RETRY_CONFIG(step):
    start with engine defaults
    override MaxRetries when the step value is nonzero
    override positive initial/maximum backoff and nonempty backoff type

SHOULD_RETRY(work, config):
    IF config.MaxRetries < 0: RETURN TRUE
    RETURN config.MaxRetries > 0 AND work.retryCount < config.MaxRetries

RETRY_AT(work, config):
    fixed:       delay := config.InitBackoff
    linear:      delay := config.InitBackoff * (work.retryCount + 1)
    exponential: delay := config.InitBackoff * 2 ^ work.retryCount
    unknown backoff type: use fixed
    delay := MIN(delay, config.MaxBackoff)
    RETURN tx.now + delay

SCHEDULE_RETRY(step, token):
    IF step is not ACTIVE or item is not NOT_COMPLETED: RETURN
    config := RESOLVE_RETRY_CONFIG(step)
    IF SHOULD_RETRY(item, config):
        at := RETRY_AT(item, config)
        EMIT work_retry_scheduled(token, incremented retryCount, at)
        schedule keyed retry task at at
    ELSE:
        EMIT work_failed(token, last error)

ON_RETRY_WAKEUP(step, token):
    IF flow missing/terminal, step not ACTIVE, or item missing: RETURN
    IF item is claimable but local dispatch unavailable:
        ask scheduler to retry delivery
    IF item is not PENDING: RETURN
    IF nextRetryAt > tx.now:
        re-arm retry at nextRetryAt
        RETURN
    IF parallelism is exhausted: RETURN
    IF handling is memoized and MEMO_LOOKUP(step, item inputs) finds outputs:
        EMIT work_succeeded(memoized outputs)
        SETTLE_STEP(step)
        RETURN
    START_WORK_ITEM(step, token, frozen step inputs overlaid with item inputs)
    AFTER_COMMIT execute the started work through its handler

WORK_DEADLINE(step, item):
    IF nested-flow step or item has no startedAt: RETURN NONE
    IF item is ACTIVE:
        timeout := invoke timeout, otherwise engine default
    ELSE IF item is COMPENSATING:
        timeout := compensation timeout, otherwise invoke timeout,
                   otherwise engine default
    ELSE: RETURN NONE
    IF timeout <= 0: RETURN NONE
    RETURN item.startedAt + timeout

ON_WORK_DEADLINE(step, token):
    deadline := WORK_DEADLINE(current step, current item)
    IF no deadline: RETURN
    IF deadline > tx.now:
        re-arm at deadline
        RETURN
    IF item is COMPENSATING:
        REQUEST_COMPENSATION_RETRY(deadline-exceeded error)
    ELSE:
        RETRY_WORK(deadline-exceeded error)
```

## Optional timers and scheduled delivery

```text
SCHEDULE_OPTIONAL_TIMEOUTS():
    IF flow is terminal: RETURN
    FOR each PENDING step with positive optional deadlines:
        anchor := REQUIRED_READY_AT(step)
        IF anchor unavailable or evaluation failed: CONTINUE
        FOR each optional input with deadline > 0:
            decision := OPTIONAL_DECISION(step, input, anchor, tx.now)
            IF decision = WAIT_UNTIL(at):
                schedule keyed task (flow, timeout, step, input) at at

ON_OPTIONAL_TIMEOUT(step):
    IF flow terminal, step missing, or step not PENDING: RETURN
    ADVANCE_FLOW()

SCHEDULE(key, at, message):
    join Timebox scheduler state in the current transaction
    create or replace the durable task if deadline/message changed
    leave an identical existing task unchanged

ON_DUE_TASK(task):
    Timebox consumes the task and runs its processor in one transaction
    join the target flow in that transaction
    route message to optional timeout, work deadline, retry,
        compensation retry, dispatch, or flow reconciliation
    IF dispatch unavailable: roll back delivery and request scheduler retry
    otherwise commit consumption and any events or schedules produced
```

Scheduled tasks stay queued until delivery, when the handler rechecks current state and applies work that is due. An optional timeout wakes the Flow to apply collection policy. If an early consumption finds an open window, normal advancement re-arms it in that same transaction.

## Nested flows

```text
START_CHILD_FLOW(step, token, workInputs):
    childID := deterministic ID from parent flow ID, step ID, and work token
    childInit := each work input wrapped as one init value
    childMetadata := inherited metadata plus parent flow/step/token
    join child aggregate in current transaction
    START_PLAN(childID, precomputed child plan, child options)

COMPLETE_PARENT_WORK(child):
    IF child has no parent metadata: RETURN no parent
    join parent aggregate in current transaction
    require parent exists
    item := referenced parent work item
    IF item no longer accepts a result: RETURN current parent
    usage := sum of the usage every child work item reported
    IF child COMPLETED:
        outputs := child's first recorded value for each attribute
        validate presence of every mapped declared parent-step output
        IF validation fails: FAIL_WORK(parent item, output error, usage)
        ELSE: COMPLETE_WORK(parent item, outputs, usage)
    ELSE:
        FAIL_WORK(parent item, child error or generic child failure, usage)
    RETURN current parent
```

Parent work start and child creation commit together. Child outcome and parent work settlement also commit together. Nested-flow attempts do not use the ordinary work deadline. Their child flows control completion.

A child's usage is summed when the child turns terminal. A flow step's own work items already hold their child's usage, so nested flows roll up level by level.

```text
REPORT_PARENT_USAGE(flow):
    IF flow is not terminal or has no parent: RETURN
    REPORT_USAGE(parent item, sum of the usage every flow work item reported)

REPORT_USAGE(item, usage):
    IF item still accepts a result or item usage equals usage: RETURN
    EMIT child_usage_updated(item, usage)
    REPORT_PARENT_USAGE(item's flow)
```

A settlement that carries usage in a terminal flow, and a child settling a parent item, end with `REPORT_PARENT_USAGE`. A child finishing after its parent item stopped accepting results calls `REPORT_USAGE` instead of settling. `child_usage_updated` replaces the item's usage with the child's latest total, so usage reported after a child's outcome still reaches every ancestor.

## Flow completion and deactivation

```text
GOALS_COMPLETE(goals):
    RETURN each goal is excluded as satisfied, COMPLETED, or SKIPPED

FLOW_COMPLETE():
    active := ACTIVE_GOALS()
    RETURN active exists AND GOALS_COMPLETE(active.steps)
        AND every planned step is terminal

FAIL_ABANDONED_WORK():
    FOR each execution whose step or flow is terminal:
        FOR each PENDING work item:
            EMIT work_failed("execution no longer active")

CHECK_TERMINAL():
    FAIL_ABANDONED_WORK()
    IF flow already terminal: RETURN
    IF FLOW_COMPLETE():
        result := merge winning goal executions' retained outputs
        add first attribute values for goal outputs excluded as satisfied
        EMIT flow_completed(result)
        MAYBE_DEACTIVATE()
    ELSE IF FLOW_FAILED():
        EMIT flow_failed(a failed step's reason, or generic flow failure)
        MAYBE_DEACTIVATE()

MAYBE_DEACTIVATE():
    IF flow not terminal or already deactivated: RETURN
    FAIL_ABANDONED_WORK()
    COMPENSATE_FLOW()
    parent := COMPLETE_PARENT_WORK(STATE)
    IF any work item is PENDING, ACTIVE, COMP_PENDING, or COMPENSATING: RETURN
    IF succeeded work still requires supported compensation: RETURN
    IF parent has not released this child: RETURN
    EMIT flow_deactivated(current terminal status)
    FOLD_SETTLED_FEEDS()
    IF flow has a parent: join parent and FOLD_FLOW_STEP_METRICS(parent step)
    FOR each child identified by a nested-flow work token:
        join child in the same transaction
        MAYBE_DEACTIVATE(child)

PARENT_RELEASED(child, parent):
    RETURN child has no parent
        OR parent is absent/deactivated
        OR referenced parent work is FAILED, COMPENSATED, or COMP_FAILED
```

A terminal flow has an outcome. A deactivated flow also has no outstanding work, compensation, or parent retention. Successful child flows can remain retained while the parent may still request rollback.

## Feeds

Sources: [feed-fold.go](../engine/internal/engine/feed-fold.go), [feeds.go](../engine/internal/engine/feeds.go), [plan feeds](../engine/pkg/plan/feeds.go).

A Feed folds settled values of its output Attributes, from every Flow, into one Catalog-wide value. Any Step that outputs or measures one of them contributes, limited to a Space's Steps when the Feed names one. Steps read a Feed through a `feed` Attribute. A Step can't register against an undefined Feed, and a Feed or Space that something refers to can't be unregistered. Feeds never retract, so only uncompensatable outputs fold.

```text
FEED_KEY(feed): the Feed ID joined with a hash of its seed, fold, sorted
    Attributes, and Space
    a definition change starts a new key whose value begins at the seed
    flows planned under the old definition keep folding into the old key

PLAN_FEEDS(catalog, steps):
    FOR each planned Step with a feed Attribute:
        the Feed it names, which registration guarantees, joins the plan
    FOR each Feed in the catalog:
        sources := planned Steps that output or measure one of the Feed's Attributes
            and, when the Feed names a Space, that the Space selects
        IF sources is not empty: the Feed joins the plan with its sources

SNAPSHOT_FEEDS(plan):
    FOR each Feed read by a planned Step through a feed Attribute:
        value := the Feed's value at FEED_KEY, or its seed if it never folded
    RETURN values by Feed ID

STEP_METRICS(step, outcome):
    IF step has no metric Attribute: RETURN nothing
    metrics :=
        succeeded: whether the step completed
        skipped: whether a predicate or required match skipped the step
        elapsed: milliseconds from step_started to step_completed or step_failed, or 0
            when skipped
        work:
            items: work items
            failed: failed work items
            attempts: total invocations across all work items, retries included,
                with average, min, and max per work item
            usage: when any work item reported usage, the sum by name over the
                work items that reported each name
    FOR each metric Attribute of step:
        value, error := evaluate its selector with each top-level metric bound by name
        IF error: omit the Attribute
        ELSE: bind {step: step ID, value: value} under the Attribute's name

FOLD_COMPLETED_FEEDS(step, produced):
    IF the plan has no Feeds: RETURN
    IF step is a nested flow:
        IF step has no compensator: FOLD_FEEDS(step, produced)
        FOLD_FLOW_STEP_METRICS(step)
    ELSE IF step has a compensator: FOLD_FEEDS(step, STEP_METRICS(step, COMPLETED))
    ELSE: FOLD_FEEDS(step, produced with STEP_METRICS(step, COMPLETED))

DELIVER_METRICS(step, outcome):
    metrics := STEP_METRICS(step, outcome)
    FOR each metric that NEEDS_OUTPUT(name, GOAL_SCOPE(KEPT_GOALS()), tx.now):
        EMIT attribute_set(step, name, value)
    IF the plan has no Feeds: RETURN
    IF outcome is FAILED and step is a nested flow: FOLD_FLOW_STEP_METRICS(step)
    ELSE: FOLD_FEEDS(step, metrics)

FOLD_FLOW_STEP_METRICS(step):
    IF the plan has no Feeds or step is neither COMPLETED nor FAILED: RETURN
    IF a child flow started by any of step's work items is not deactivated: RETURN
    FOLD_FEEDS(step, STEP_METRICS(step, step's outcome))

FOLD_SETTLED_FEEDS():
    FOR each COMPLETED step with a compensator:
        kept := work items that are SUCCEEDED or COMP_FAILED
        FOLD_FEEDS(step, COLLECT_STEP_OUTPUTS over kept)

FOLD_FEEDS(step, produced):
    FOR each Feed in the plan, in ID order:
        IF step is not among the Feed's planned sources: CONTINUE
        outputs := produced values whose names are Feed Attributes
        IF outputs is empty: CONTINUE
        join the Feed's aggregate in this transaction
        current := its value, or the seed if it never folded
        result := evaluate fold once with feed bound to current
            and all matching outputs bound by name
        IF evaluation or serialization failed: EMIT feed_fold_failed(outputs, error)
        ELSE IF result differs from current: EMIT feed_folded(result)
```

Folds commit with `step_completed`, `step_failed`, `step_skipped`, or `flow_deactivated`. Each fold receives the watched values from one contribution. A Feed that watches both outputs and metrics from a Step receives both in one fold when they settle together, or in separate folds when they settle at different times. Folds use the Step's produced outputs, since the Flow drops outputs nothing consumes. A failed fold leaves the value as it was and the Flow unaffected. A Step with a compensator contributes its outputs at deactivation, and only from its uncompensated work. Contributions apply in the order their transactions commit, which can differ from the order Steps completed, so a fold suits Feeds best when its result is independent of that order. Each Flow, child Flows included, reads the snapshot it took at start, and folds under the Space membership it was planned with.

The engine supplies a `metric` Attribute's value. Its `selector`, in any registered language, picks or reshapes that value from the measured metrics, and registration compiles it. Metrics describe how a Step finished, so they fold with `step_completed`, `step_failed`, or a `step_skipped` that a predicate or required match decided, ahead of any compensation or deactivation. A completed or failed nested-flow Step instead folds its metrics once every child flow it started has deactivated, since a child can still report usage after the Step settles, and its `elapsed` still ends at the Step's own completion. Each metric value names its Step, so one fold can key contributions from many Steps by producer. A metric Attribute is a producer like an output: the planner gives it provider edges, and every finished Step records the metric values its consumers need as Flow Attributes. Outputs come only from completed Steps, while metrics come from completed, failed, and skipped Steps alike, so a Step that handles failures or skips can run on its provider's metrics.

## Compensation

Source: [work-compensate.go](../engine/internal/engine/work-compensate.go).

```text
FLOW_ROLLS_BACK(step):
    IF flow FAILED: RETURN TRUE
    RETURN step is outside GOAL_SCOPE(KEPT_GOALS())

COMPENSATE_FLOW():
    IF any compensation item is COMP_PENDING or COMPENSATING: RETURN
    running := ACTIVE steps with FLOW_ROLLS_BACK(step)
    pending := non-ACTIVE steps with SUCCEEDED work, a compensator,
               and FLOW_ROLLS_BACK(step)
    wave := pending steps with no downstream step in pending or running,
            including downstream steps reached transitively
    FOR each step in wave: START_STEP_COMPENSATIONS(step)

START_STEP_COMPENSATIONS(step):
    IF no compensator: RETURN
    FOR each SUCCEEDED work item:
        args := attributes marked compensated
            input attributes read from frozen inputs overlaid with item inputs
            output attributes read from the item's raw outputs
            use the handler's mapped argument names
        validate transition
        for async HTTP compensation, generate a command-local secret and compute its hash
        EMIT comp_started(token, optional callback hash)
        schedule compensation attempt deadline when applicable
        AFTER_COMMIT invoke compensator(token, args)

ON_COMPENSATION_SUCCESS(step, token):
    IF item not COMP_PENDING or COMPENSATING: RETURN
    EMIT comp_succeeded(token)
    COMPENSATE_FLOW()
    MAYBE_DEACTIVATE()

ON_COMPENSATION_FAILURE(step, token, permanentError):
    IF item not COMP_PENDING or COMPENSATING: RETURN
    EMIT comp_failed(token, permanentError)
    COMPENSATE_FLOW()
    MAYBE_DEACTIVATE()

REQUEST_COMPENSATION_RETRY(step, token, retryableError):
    IF item not COMPENSATING: RETURN
    IF SHOULD_RETRY(item, RESOLVE_RETRY_CONFIG(step)):
        at := RETRY_AT(item, config)
        EMIT comp_retry_scheduled(token, incremented retryCount, at, error)
        schedule keyed compensation retry at at
    ELSE:
        ON_COMPENSATION_FAILURE(step, token, error)

ON_COMPENSATION_RETRY(step, token):
    IF flow missing, item missing, or item not COMP_PENDING: RETURN
    IF nextRetryAt > tx.now:
        re-arm at nextRetryAt
        RETURN
    IF local dispatch unavailable:
        request scheduler retry
        RETURN
    for async HTTP compensation, generate a command-local secret and compute its hash
    EMIT comp_started(token, optional callback hash)
    schedule compensation attempt deadline when applicable
    AFTER_COMMIT invoke compensator using reconstructed compensation arguments
```

Compensation is automatic wherever a step declares a compensator, including in child flows. Step failure compensates that step's already-succeeded work, independently of whole-flow rollback. Flow rollback proceeds from downstream consumers toward upstream providers, one settled wave at a time. Rollback starts before the flow is terminal: once a goal set fails, steps that no remaining fallback set can reach unwind while the fallback runs. Goal sets fail only forward, so that set of steps only grows, and every consumer of such a step belongs to it too. A step still running in that set holds back its own wave and its providers' waves until it settles. Ordinary work and compensation use the item's recorded retry counter and the same retry configuration.

## Startup, replay, and recovery

Sources: [engine-start.go](../engine/internal/engine/engine-start.go), [recover.go](../engine/internal/engine/recover.go), [reconcile.go](../engine/internal/engine/reconcile.go).

```text
START_ENGINE():
    load this node's health state
    start durable scheduler processing
    FOR each page of the active root and child flow indexes, including terminal retained flows:
        schedule immediate reconciliation for each indexed flow

RECOVER_FLOW(flowID):
    TRANSACT:
        join flow
        restore snapshot and replay remaining events in sequence
        IF flow absent or deactivated: RETURN
        validate parent metadata

        FOR each step with a compensator:
            re-arm COMP_PENDING items at MAX(tx.now, nextRetryAt)
            IF succeeded items need whole-flow rollback:
                COMPENSATE_FLOW()
            ELSE IF succeeded items need compensation because the step failed:
                SETTLE_STEP(step)

        FOR every work item:
            IF WORK_DEADLINE(step, item) exists:
                restore its attempt-deadline task

        FOR each ACTIVE step with no work items:
            CONTINUE_STEP_WORK(step)

        IF flow terminal:
            MAYBE_DEACTIVATE()
            RETURN

        FOR each ACTIVE step with due PENDING work and parallelism capacity:
            schedule immediate work-dispatch task
        FOR each PENDING work item:
            IF nextRetryAt exists: restore retry task at nextRetryAt
            ELSE IF execution ACTIVE: schedule immediate retry task
        ADVANCE_FLOW()

ON_COMMITTED_DISPATCH_DEFERRED(flowID):
    schedule flow reconciliation after local dispatch backoff

STOP_ENGINE():
    cancel engine context
    wait for scheduler to stop
    attempt to save catalog and cluster snapshots
    close storage backend
```

Replay reconstructs attribute arrival history, frozen execution inputs, work state, and terminal step completions. Recovery derives required anchors and optional windows from those facts, restores outstanding wakeups, and resumes the same advancement algorithm.
