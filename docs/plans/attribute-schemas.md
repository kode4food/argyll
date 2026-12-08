# Schemas

An Attribute is untyped by default and accepts any JSON value. Registering a JSON Schema for an Attribute name in the Catalog gives it a type. Argyll checks typed names when Steps and schemas are registered, and passes the schemas to the agent worker and MCP so models produce well-formed values.

## Decisions

- **Name.** The industry term is "schema" (OpenAPI `components/schemas`, Schema Registry). The catalog resource is a Schema, keyed by Attribute name, at `/engine/schemas/{name}`.
- **Format.** JSON Schema 2020-12, which is also the schema dialect of OpenAPI 3.1. Schemas are self-contained: internal `$defs` and `$ref` resolve within the schema, and registration rejects external `$ref`.
- **Storage.** Schemas live in `CatalogState`. Schema changes and Step registration share the Catalog aggregate, so their checks serialize.
- **Snapshot.** Each plan copies the schemas of the names it touches, as it copies Step definitions. Long-lived Flows keep the schemas they started with.
- **Runtime trust.** The engine trusts values at runtime: `init`, Step outputs, and Feed folds pass through as they arrive. Checks happen at registration time, and the agent worker guides the model toward conforming output.
- **Compatibility.** A schema change that breaks a registered Step is rejected.

## [x] Phase 1: Catalog and Registration Checks

### Model

- `api.Schema` holds `name`, `schema` (the JSON Schema document), and `description`.
- `CatalogState.Schemas` (`api.Schemas`) sits next to `Feeds` and `Attributes` in `engine/pkg/api/state.go`.
- `ExecutionPlan.Schemas` holds the plan's snapshot. Child plans carry their own.

### Events

- `schema_registered`, `schema_updated`, and `schema_unregistered` on the Catalog aggregate, raised through `catalogTx` like Step events.
- Catalog reducers apply them to `CatalogState.Schemas`.

### API

- `GET /engine/schemas` lists Schemas.
- `POST /engine/schemas` registers a Schema, as the other catalog collections do: an equal Schema succeeds unchanged and a different one conflicts.
- `PUT /engine/schemas/{name}` replaces an existing Schema.
- `GET /engine/schemas/{name}` returns one Schema.
- `DELETE /engine/schemas/{name}` returns the name to untyped.
- Document them in `docs/api/engine-api.yaml`, following the Zalando guidelines.

### Checks

Registering a schema:

- Compile the schema against the 2020-12 metaschema with `santhosh-tekuri/jsonschema/v6`, already used by `mcp` and `workers/agent`.
- Reject external `$ref`.
- Re-check every Step that declares the name, in the same Catalog transaction, and reject the change when one fails.

Registering a Step, inside `validateStepUpsert`:

- Check `const` values and optional `default` values of typed names against their schemas. A default stands in for the collected input, so a `collect: all` or `collect: some` default is an array of conforming values.

Feed seeds start a fold accumulator, whose shape belongs to the fold script, so Feeds stay outside these checks.

### Planning

- `planRequest` already reads the Catalog. The planner copies the schema of every name the planned Steps declare into `ExecutionPlan.Schemas`, covering init-supplied inputs, goal outputs, and const inputs alongside the graph edges.
- Child plans are precomputed with the parent plan and carry their own copy.

### Docs

- `docs/api/engine-api.yaml`: schema resources, `ExecutionPlan.Schemas`, and the new events.
- `docs/algorithm.md`: schema snapshots at planning time.
- `.agents/rules/project.md`: update the known gap on input type validation to describe registration-time checks.

## [x] Phase 2: Agent Worker and MCP

### Collection Shapes

Derive the schema a Step receives under its collection policy:

| Policy | Shape |
| --- | --- |
| `first`, `last` | `T` |
| `some`, `all` | array of `T` |
| `for_each` | one item of `T` |

The worker inlines internal `$ref`s before embedding a schema, so wrapping `T` in an array keeps its meaning. A reference that leads back into itself widens to any value, keywords beside a reference join it under `allOf`, and an expansion past 10,000 nodes fails the attempt. `finish` checks use the schema as registered, so they resolve references exactly. An agent's declared schemas also key its memoized results. A mapping selector reshapes the value, so selector-mapped Attributes accept any value. Const inputs use `T`, and meta and feed inputs accept any value.

### Agent Worker

- The engine sends the plan's schemas for the Step's names in the invoke request, so the worker reads nothing from the Catalog. `step.Runtime` exposes the plan's schemas to handlers.
- `inputSchema` and `finishSpec` use those schemas and fall back to `{}` for untyped names.
- The worker checks `finish` arguments against the output schemas and replies with the first mismatch so the model can correct it. Accepted outputs go to the engine as they are.
- Inlined schemas carry no `$ref`, which every provider accepts. The `typed_tools` model capability rewrites top-level untyped tool properties as JSON-encoded strings and decodes them from the tool call.
- `MODEL_CAPABILITIES`, `MODEL_PRICES`, and `PREFIX_THRESHOLDS` accept inline JSON as well as a file path, so an env file can set `typed_tools`.

### MCP

- `list_schemas`, `get_schema`, `register_schema`, `update_schema`, and `unregister_schema`.
- `analyze_openapi_contract` reports a `json_schema` for each input and output: a self-contained JSON Schema 2020-12 document, built by marshaling the OpenAPI schema, moving referenced components into `$defs`, turning OpenAPI 3.0 `nullable` and Boolean exclusive bounds into their 2020-12 forms, and dropping OpenAPI-only keywords. The ingestion guidance has the agent register it with `register_schema` once the Steps are applied.
- The engine semantics guidance and README describe schemas.

## [x] Phase 3: Structural Types in argex

This work landed upstream in `kode4food/argex` v0.1.12 and v0.1.13.

- `TypeSet` and `TypeTag` merge into `Kind`, and the constants become `KindBool`, `KindNumber`, and so on.
- A `Shape` embeds a `Kind` and adds known object fields, whether the object is closed, and the array element shape. Existing checks keep reading the kind.
- `Program.Input` reports the input shape an expression needs, inferred from how it reads `this` and bare names. Field access and indexing add fields and elements, single-name `let` bindings and the element binding of a single collection stage carry what they bind, and operators and functions record the kinds they accept. Plain access needs its member present.
- `Program.Output` returns the result shape, with its kind, the fields of an object literal result, and the element shape of a `map` result.
- `Shape.Satisfies` reports whether a value can fit two shapes. It follows fields and elements, and recursive shapes compare safely.
- argex stays schema-agnostic, and compiling takes no input types.

## [x] Phase 4: Static Script Checks

- Argyll depends on argex v0.1.13 and its `Kind*` constants.
- The engine hands each Step and the compiled schemas of its typed Attributes to the script registry, which asks each language environment whether the Step's scripts satisfy them. How an environment answers stays inside it.
- The ArgEx environment converts each compiled schema to an argex `Shape`. `type` gives the kind, with `integer` as a number. A field outside `required` adds `missing`, `additionalProperties: false` closes an object that has no `patternProperties`, and `items` gives the element shape. Other keywords drop away, which only widens the shape, and recursive references become recursive shapes.
- Scripts read each typed input by its mapped name and bare-name aliases, under its collection policy: an array for `some` and `all`, one item at a time under `for_each`, and `missing` added when optional. An input selector reshapes its input, so the result stays untyped, and `collect: none` inputs stay untyped.
- Step registration checks that the typed inputs satisfy the input shape each predicate, `match` script, and input selector needs. A `match` script reads one candidate value.
- Each output an argex Script Step's result shapes must satisfy its schema, where the output may be absent.
- Schema registration and updates run the same checks for every Step that declares the name.
- Runtime compiles stay untyped, so the script cache key keeps its form.
- Lua scripts, metric selectors, Feed folds, and Space selectors stay untyped.

## [x] Web UI

- "Manage Schemas" in the Catalog menu lists schemas, edits them in a JSON editor, suggests the declared names that have no schema yet, and shows the Steps that declare each name.
- The catalog subscription keeps schemas current through the schema events.

## [ ] Phase 5: Typed Code Generation

The MCP code tools read the Catalog's Schemas and emit native types for typed Attributes, so a handler works with Go structs or Python `TypedDict`s in place of untyped argument maps. Untyped names keep `any` and `Any`.

### Scope

- `sdk_step_template` emits typed handlers for SDK-hosted service Steps.
- `generate_step_impl` returns type declarations next to its registration code, for the service that implements the endpoint.
- External service templates and script templates carry no handler, so their output stays as it is.
- The SDKs and the engine API stay as they are, apart from the `argyll-gen` tag fix below.

### Schema Source

- Both tools fetch `GET /engine/schemas` once per call through the server's existing engine client, and pick the Schemas of the names they render.
- A failed fetch fails the call with the engine's problem detail. A missing name is untyped.
- The OpenAPI ingestion guidance already registers Schemas after applying Steps. Add a line saying to register them before calling either tool, so the generated types use them.

### Type Mapping

A new package `mcp/internal/typegen` turns Schemas into a language-neutral type model, and one renderer per language turns that model into source.

- Compile each Schema with `santhosh-tekuri/jsonschema/v6`, already an `mcp` dependency, and walk the compiled `*jsonschema.Schema`, as `engine/internal/engine/script/argex-schemas.go` does. References resolve through the compiled `Ref`, so `$defs` need no handling of their own.
- Each reachable object schema with `properties` becomes a named type. The type for an Attribute's root schema takes the Attribute's name, a `$defs` entry takes its definition name, and a nested property object takes its parent's name plus the property name. A name that collides gets a numeric suffix.
- A compiled schema maps to one type, keyed by its pointer, so a shared or recursive reference renders once and refers to itself by name.

| Schema | Go | Python |
| --- | --- | --- |
| `string` | `string` | `str` |
| `integer` | `int64` | `int` |
| `number` | `float64` | `float` |
| `boolean` | `bool` | `bool` |
| `array` with `items` | `[]T` | `list[T]` |
| `object` with `properties` | named struct | named `TypedDict` |
| `object` with only `additionalProperties` | `map[string]T` | `dict[str, T]` |
| one type plus `null` | `*T` | `Optional[T]` |
| anything else | `any` | `Any` |

- "Anything else" covers a missing `type`, multiple non-null types, `oneOf`, `anyOf`, `allOf`, `not`, and `const` alone. Keywords that only narrow a value, such as `enum`, `minimum`, `pattern`, and `format`, render the base type.
- A property outside `required` is a pointer with `omitempty` in Go and `NotRequired[T]` in Python.
- A Go struct field that refers to its own struct by value becomes a pointer, so recursive types compile.
- Go field names come from `ExportedName` rules, and each field keeps its exact JSON name in its tag. Python keys keep their exact JSON names. A Python type with any key that is not an identifier, or is a keyword, uses the functional `TypedDict("Name", {...})` form.
- Python output imports `NotRequired` from `typing`, which needs Python 3.11.

### Attribute Shapes

The value a handler receives follows the collection shapes from Phase 2:

| Input | Handler type |
| --- | --- |
| required, `first` or `last` | `T` |
| required, `some` or `all` | array of `T` |
| optional | the required form, absent when not supplied |
| `for_each` | one item of `T` |
| const | `T` |
| meta, feed, or selector-mapped | untyped |

Outputs use `T`. An output with a mapping selector is untyped, because the selector reshapes it.

`sdk_step_template` takes Attribute names without roles or collection policies, so its inputs are required `first` inputs and its outputs are plain outputs.

### Go Templates

- A sync SDK-hosted Go template becomes an `argyll-gen` source file: an args struct, a result struct, the named types they use, and a `//argyll:step` function returning the result struct, with the `//go:generate go run github.com/kode4food/argyll/sdk/go/gen/cmd/argyll-gen -server .` line from the SDK README, which also generates a `main` that serves the generated Steps. This replaces the `api.Args` handler and the builder chain, because `argyll-gen` derives the registration from the structs.
- Each args and result field carries its Attribute name in an `argyll` tag, so qualified names survive.
- `argyll-gen` has no async form, so the async Go template keeps its `api.Args` handler and builder chain. It adds the named types and decodes nothing, so the handler author can convert the arguments with them.
- `generate_step_impl` for Go adds a `types` source block: the named types with `json` tags, plus `<Step>Args` and `<Step>Result` structs over the Step's inputs and outputs, for the service implementing the endpoint.

### `argyll-gen` Qualified Names

`ParseOptions` in `sdk/go/gen/internal/generator/options.go` treats a leading `key:value` segment as an option, so a tag such as `argyll:"urn:acme:billing/order"` reads as an option named `urn`.

- A leading segment is an option only when its key is a known property name. Any other leading segment is the head, so a qualified Attribute name works as a field's name.
- Directives share the parser and keep their behavior.
- Add `gen_test.go` cases for a qualified field name, alone and with options.

### Python Templates

- The SDK-hosted Python template declares `<Step>Args` and `<Step>Result` `TypedDict`s over its inputs and outputs, plus the named types they use, and types the handler as `def invoke_step(ctx: StepContext, args: <Step>Args) -> <Step>Result`. A `TypedDict` is a plain `dict` at runtime, so the SDK needs no change. The async template types its handler the same way.
- `generate_step_impl` for Python adds the same declarations as a `types` source block.

### Tool Results

- `sdk_step_template` keeps returning `language` and `code`, and the code carries the types.
- `stepImplResult` gains a `types` field holding the declarations. It is empty when the Step declares no typed names.
- Tool descriptions, `sdk-steps.md`, `go-steps.md`, `python-steps.md`, and the `implement_step` prompt describe the typed output.

### Tests

- `typegen` table tests cover each row of the mapping table, optional properties, `$defs`, a shared reference rendered once, a recursive type, name collisions, and qualified and non-identifier names, with exact source comparisons.
- MCP tool tests serve a fake `/engine/schemas` and compare the rendered code exactly for a typed sync Go template, an async Go template, a Python template, and `generate_step_impl` in both languages.
- A Go test compiles a rendered sync template in a temporary module that replaces the SDK with the local copy, runs `argyll-gen`, and builds it, so the template stays valid.
- A Python test imports a rendered template with the local SDK on the path.

### Docs

- `mcp/README.md` describes the typed output.
- In site-argyll, the Go and Python SDK pages and the Schemas concept page mention that the MCP code tools generate types from Schemas.
