# Engine semantics

Read `/engine/api` for the full registration contract. Use `agent_capabilities` before choosing an agent provider, model, effort, or MCP tool configuration. Availability comes from the engine's workers; do not invent supported models or tools.

## Initial values and collection

`init` maps Attribute names to arrays of values. A present key declares the resolved values for that name, freezes them for this Flow, and prunes its providers even if a provider is included for other outputs. An absent key permits providers and optional fallback. `[]` explicitly declares zero values; it is not equivalent to omission or a request for a default.

Required `first` and `last` need a value and can fail with empty init. `some` and `all` accept explicitly empty init; `for_each` then creates zero work items. A required match predicate with no matching candidates can skip the Step. Optional collection falls back to its configured JSON default, or omits the input without one, when its collection policy cannot be fulfilled. An optional `some` or `all` with explicit empty init resolves to an empty array.

`preview_plan` reports selected Steps and missing external input names. It does not execute scripts, prove service availability, or guarantee runtime collection and matching will succeed. Goals name Steps, not Attributes. The `else` chain supplies fallback goal sets when an earlier set becomes impossible.

## Schemas

An Attribute name accepts any JSON value until `register_schema` gives it a Schema, a JSON Schema 2020-12 document that `update_schema` replaces. Registration checks the const values and optional defaults of Steps that declare the name, with `some` and `all` defaults as arrays of conforming values. It also checks how their Argyll Expressions read the typed values, so a predicate, `match` script, or input selector that reads a typed value in a way that always fails is rejected, and so is a Script Step result that conflicts with an output's schema. A schema change that breaks a registered Step is rejected. Each plan records the schemas of the names its Steps declare, so a running Flow keeps the schemas it started with. Runtime values pass through as they arrive. Agent Steps see their typed inputs and outputs, and the agent worker sends mismatched `finish` outputs back to the model to correct.

## Flow outcome and settlement

`get_flow_status` and `query_flows` report `active` until the Flow deactivates, then `completed` or `failed`. `get_flow` reports the outcome as soon as the Flow turns terminal, while work, child Flows, or compensation may still be settling; `deactivated_at` is set once settlement finishes. `query_flows` lists root Flows only.

## Feeds and metrics

Each Flow, including a child Flow, reads Feed snapshots taken at its own start. Later Feed folds do not change those inputs. Feed sources and Space membership are fixed by the plan. Changing a Feed's seed, fold, Attributes, or Space starts a new version at its seed; already planned Flows continue folding into the old version.

Ordinary outputs fold when their Step completes. Outputs of compensatable Steps fold at Flow deactivation, retaining only uncompensated work. Metrics can fold earlier at Step completion, failure, or predicate/match skip; nested-flow metrics wait for all children to deactivate. A Feed watching both outputs and metrics can therefore receive separate contributions. Fold order follows transaction commits, not Step completion order. A failed fold leaves the Feed unchanged and does not fail the Flow.
