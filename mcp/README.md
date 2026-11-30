# Argyll MCP

This MCP server exposes both the Argyll runtime surface and an OpenAPI-driven design surface. It supports step management, flow visibility and control, execution plan previews, health inspection, engine state, and tools for analyzing external REST/JSON services into planner-oriented step registrations.

## Tools

- `analyze_openapi_contract` - extract neutral REST contract facts from an OpenAPI spec for LLM-driven Argyll registration design.
- `analyze_service_spec` - analyze one external REST/JSON service spec and summarize the operations it exposes.
- `analyze_service_landscape` - analyze multiple service specs together and describe cross-service planning links and missing attributes.
- `generate_step_impl` - generate Go SDK or Python HTTP registration code preserving the supplied Step. It does not implement service endpoints; use `sdk_step_template` for a separate handler scaffold.
- `diff_proposed_steps` - compare proposed step registrations with the live catalog without applying them, and classify each as create, update, or skip.
- `apply_proposed_steps` - apply the required creates and updates for a proposed Step set. Use `skip_updates: true` to register new Steps only. Operations are sequential, not atomic: errors include applied, skipped, failed, and pending operations. A failed request can have committed; read the catalog before retrying. Readback verifies mappings, matches, and metric selectors, not runtime behavior.
- `list_steps` - list all registered steps.
- `register_step` - register a new step.
- `get_step` - fetch a single step by ID.
- `update_step` - update a step by ID.
- `unregister_step` - remove a step by ID.
- `preview_plan` - preview an execution plan from ordered fallback goal sets and init state. Any step can be a goal, including one without outputs.
- `list_flows` - list one page of flows, newest first.
- `query_flows` - query flows by status, tags, ID prefix, and pagination, newest first.
- `get_flow` - fetch a single flow by ID.
- `get_flow_status` - fetch the lightweight status payload for a single flow.
- `get_flow_events` - fetch a flow's event history in order.
- `start_flow` - start a new flow from goal sets, optional init state, tags, and space. Without an ID, it generates one from the first goal set's step IDs and a hash of the current time.
- `list_spaces`, `get_space`, `list_space_steps` - read spaces and the steps they select.
- `preview_space` - show which steps a space would select without saving it.
- `register_space`, `update_space`, `unregister_space` - manage spaces.
- `list_feeds`, `get_feed` - read feeds and their current values.
- `register_feed`, `update_feed`, `unregister_feed` - manage feeds.
- `list_schemas`, `get_schema` - read the Schemas that give Attribute names a type.
- `register_schema`, `update_schema`, `unregister_schema` - manage Schemas.
- `engine_state` - fetch the current engine state.
- `agent_capabilities` - discover worker-provided models, efforts, and MCP tools before configuring agent Steps.
- `list_step_health` - list health for all steps.
- `get_step_health` - fetch health for a single step.
- `sdk_step_template` - return a minimal Go or Python SDK step template. Use `step_type: "service"`, set `action_mode: "async"` when needed, and set `external: true` when an existing HTTP endpoint implements the step.

## Resources

- `/engine/api` - full engine OpenAPI schema as YAML.
- `/engine/semantics` - init declarations, collection policies, Schemas, Flow settlement, and Feed timing and versions.

- `/sdk/steps` - SDK step implementation guidance.
- `/sdk/go/steps` - Go SDK step patterns.
- `/sdk/python/steps` - Python SDK step patterns.
- `/openapi/ingestion` - OpenAPI ingestion guidance. Ingestion means turning operations from external OpenAPI services into Argyll step registrations.

## Prompts

- `implement_step` - guide an agent through implementing a step with the Go or Python SDK.
- `ingest_openapi_services` - guide an agent through ingesting OpenAPI services: analyzing contracts, authoring registrations, verifying saved registrations, and previewing a plan.

## LLM Workflow Example

An LLM can use this MCP to analyze external service specs, author planner-oriented Argyll step registrations, preview the resulting plans, and surface any remaining mapping gaps for the user to resolve.

`analyze_openapi_contract` includes an `argyll_capabilities` block describing declarative step features the LLM can rely on. This includes `required.mapping`, `optional.mapping`, `output.mapping`, and `required.match`. The tool reports neutral contract facts. The LLM uses those facts to author Argyll step definitions with role-specific configuration for field names, transformations, and matches.

The same capability block also advertises endpoint arguments. Argyll replaces `{name}` placeholders in HTTP step endpoints with runtime args, so OpenAPI path and query parameters are represented as endpoint placeholders such as `/customers/{customerId}?type={type}`.

Example user request to the LLM:

> We have a customer service and an order service. Analyze both OpenAPI specs, figure out what Argyll steps we should register, apply the non-redundant registrations, and preview whether Argyll can plan an order flow from the initial customer email and items.

The analysis tools accept `existing_steps` as an object keyed by Step ID, such as `{"lookup":{"name":"Look up customer"}}`.

One reasonable tool sequence is:

1. `analyze_service_landscape` Input: both service specs plus any existing registered steps. Output: discovered relationships and missing attributes.
2. `analyze_openapi_contract` Input: each OpenAPI spec. Output: neutral service facts and Argyll capability guidance.
3. LLM-authored step definitions: consistent attributes used by the planner, role-specific mappings, and required matches where the service contract and business flow justify them.
4. `diff_proposed_steps` Input: the authored steps. Output: create/update/skip decisions against the live catalog.
5. `apply_proposed_steps` Input: the authored steps. Output: applied registrations plus verification after reading them back.
6. `preview_plan` Input: likely goal steps and initial attrs. Output: whether Argyll can now build the expected plan.
7. `generate_step_impl` Input: a proposed Step. Output: registration code retaining the supplied definition and notes identifying the service implementation work still required.

Example LLM instruction:

```text
Use the Argyll MCP to analyze these two OpenAPI specs. First run analyze_service_landscape to understand the cross-service graph. Then use analyze_openapi_contract for each spec, author Argyll step definitions used by the planner from the contract facts, compare and apply the required steps, and preview a plan for creating an order from customer_email + items. Explain which steps came directly from the OpenAPI docs and identify any remaining missing attributes.
```

Use the MCP to discover the planner graph, register Steps, and verify the resulting plan. The MCP reports missing Attributes for the user to resolve.

## Run

```bash
make run
```

Override the Argyll URL:

```bash
./dist/argyll-mcp -url "$ARGYLL_URL"
```

Serve Streamable HTTP at `/mcp` instead of stdio:

```bash
./dist/argyll-mcp -url "$ARGYLL_URL" -listen :8071
```

HTTP tools call the engine with the caller's `Authorization` header when present. When the engine requires authentication, callers must supply their own bearer token for tools that access protected routes.

For stdio, configure the service account with `ARGYLL_TOKEN_URL`, `ARGYLL_CLIENT_ID`, and `ARGYLL_CLIENT_SECRET`. The executable renews the service account token before it expires.

## Build

```bash
make build
```

## Example JSON-RPC (stdio framing)

Messages are newline-delimited JSON (one JSON-RPC object per line).

```json
{"jsonrpc":"2.0","id":1,"method":"initialize"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"preview_plan","arguments":{"goals":{"steps":["step-a","step-b"],"else":{"steps":["step-c"]}},"init":{"input":["value"]}}}}
```
