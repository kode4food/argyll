# Argyll <img src="./web/public/argyll-logo.png" align="right" height="100"/>

### Goal-Driven Orchestrator

[![Build Status](https://github.com/argyll-systems/argyll/workflows/Build/badge.svg)](https://github.com/argyll-systems/argyll/actions) [![Code Coverage](https://qlty.sh/gh/argyll-systems/projects/argyll/coverage.svg)](https://qlty.sh/gh/argyll-systems/projects/argyll) [![Maintainability](https://qlty.sh/gh/argyll-systems/projects/argyll/maintainability.svg)](https://qlty.sh/gh/argyll-systems/projects/argyll) [![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](https://github.com/argyll-systems/argyll/blob/main/LICENSE)

Argyll is a goal-driven orchestrator. It builds the minimum execution plan needed to reach a Flow's Goals. Steps declare named inputs and outputs. Argyll connects them, runs independent work in parallel, and records every state change for recovery and inspection.

![Argyll UI Screenshot](./docs/img/screenshot.gif)

## Run Argyll

Copy `.env.example` to `.env` and set `ARGYLL_ADMIN_PASSWORD` to the password for the first admin. Add the same line to an existing `.env` instead. Then start the stack:

```bash
docker compose up
```

Open the UI at `http://localhost:8080` and sign in as `admin` with that password. `ARGYLL_ADMIN_USER` in the same file sets another username. Keycloak creates this admin when it first creates the realm, and the admin adds other people in the Keycloak admin console.

The engine API listens at `http://localhost:8080`. See [Authentication](https://www.argyll.app/docs/guides/configuration/#authentication) for scripts that use a Keycloak token.

The Compose stack is for trying Argyll and local development. To run Argyll for your team, see [Deploy on Kubernetes](https://www.argyll.app/docs/getting-started/kubernetes/) and the [Helm chart](deploy/).

## Documentation

- [Quick Start](https://www.argyll.app/docs/getting-started/quickstart/)
- [Concepts and Guides](https://www.argyll.app/docs/)
- [Go SDK](https://www.argyll.app/docs/sdks/go/)
- [Python SDK](https://www.argyll.app/docs/sdks/python/)
- [Embedding](https://www.argyll.app/docs/guides/embedding/)
- [Project development and API specifications](docs/)

Argyll is under active development. Core flow execution, retries, async work, memoization, compensation, SDKs, and the web UI are available today.
