# Argyll

Distributed, goal-oriented flow processing system using lazy evaluation and event sourcing. Steps declare input/output dependencies; the engine orchestrates execution based on state availability, executing only the minimal set of steps needed to reach specified goals.

## Build & Test

```bash
# Go
cd engine && make test

# TypeScript
cd web && npm run format && npm test && npm run lint && npm run type-check
```

## Docker

```bash
docker compose up                      # All services
docker compose up gateway              # Core only
docker compose logs -f engine-1        # Follow logs
```

## Package Structure

```
engine/
  internal/
    engine/      # Core orchestration (engine.go, flow.go, flow-exec.go, step.go, work-exec.go)
    client/      # HTTP client for step invocation
    config/      # Configuration management
    server/      # HTTP/WebSocket API (Gin-based)
  pkg/
    api/         # Public types and interfaces
    events/      # Event key helpers and aggregates
  cmd/argyll/    # Main entry point
  tests/         # Integration tests
web/             # React UI (atomic design)
examples/        # Sample step implementations
```

## Known Gaps

- Script security has sandboxing but no resource limits
- Flows activate immediately; there is no separate pending flow state
- Schemas check const values, optional defaults, and Argyll Expressions at registration, and runtime values pass through as they arrive

## API

Require an explicit language for every caller-supplied script. Only the web UI may preselect a scripting language.

- Engine API: `/docs/api/engine-api.yaml`
- Step Interface: `/docs/api/step-interface.yaml`
- Agent Worker Contract: `/docs/api/agent-worker.yaml`
- Web UI Chat Contract: `/docs/api/chat.yaml`
- Base path: `/engine`
- API design must follow the [Zalando RESTful API and Event Scheme Guidelines](https://opensource.zalando.com/restful-api-guidelines/)

### Step Request/Response

The request body is the input arguments. Execution context travels in headers: `Argyll-Flow-ID`, `Argyll-Step-ID`, `Argyll-Work-Token`, and `Argyll-Webhook-URL` for async actions. A 2xx response returns the outputs directly. A failure returns non-2xx with `application/problem+json`, where `5xx`, `408`, and `429` retry and other statuses fail permanently.

```json
// Request
{ "key": "value" }

// Response
{ "result": "value" }
```

## Web UI

- Location: `/web`
- Tech: React 19 + TypeScript
- Port: 3001
- API: Connects to engine at `http://localhost:8080`

Features: Dashboard, step management, flow viewer, flow creation with goal selection and required input detection.

## Before Committing

```bash
# Go
cd engine && make test

# TypeScript
cd web && npm run format && npm test && npm run lint && npm run type-check
```

## Testing Requirements

- **Go**: Minimum 90% test coverage, black-box tests only
- **TypeScript**: Minimum 90% test coverage, component tests colocated

## Code Quality

- No magic numbers - use named constants
- Prefer simple solutions over abstractions
- Only make changes directly requested
- Read files before editing them

## Backward Compatibility

This project is in active development with no established user base. Change the code freely, and take the breaking change whenever it leaves the system simpler.
