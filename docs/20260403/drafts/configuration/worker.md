# Worker Configuration

## Overview

The worker is the presentation layer (`src/presentation/worker/`) responsible for assembling all adapters, wiring dependencies, and running the job processing loop. It reads a YAML configuration file, applies any environment variable overrides, constructs the pipeline with the resolved adapters, and manages the full application lifecycle from startup through graceful shutdown.

## Configuration File

By default the worker looks for `naoki.yaml` in the repository root. `naoki.example.yaml` is the authoritative reference for all field names and defaults — the sections below describe the structure conceptually.

> Note: specific field names below are approximate. Consult `naoki.example.yaml` for exact keys.

### `database`

Connection settings for the job queue store (SQLite path or equivalent).

```yaml
database:
  path: ./naoki.db
```

### `llm`

Model configuration per agent tier. Maps tier names (e.g. `fast`, `balanced`, `powerful`) to provider/model strings.

```yaml
llm:
  models:
    fast: deepseek/deepseek-chat
    balanced: deepseek/deepseek-chat
    powerful: deepseek/deepseek-reasoner
  api_key: ""  # prefer env override
```

### `issue_trackers`

One or more issue tracker integrations (e.g. Linear, GitHub Issues). Each entry specifies the provider, credentials, and which team or project to poll for work.

```yaml
issue_trackers:
  - provider: linear
    api_key: ""   # prefer env override
    team_id: ""
```

### `repositories`

Local repository roots the worker is allowed to create workspaces under.

```yaml
repositories:
  - path: /path/to/repo
```

### `worker`

Tuning knobs for the worker loop itself.

```yaml
worker:
  poll_interval: 10s
  max_concurrent_jobs: 1
  workspace_base: ./workspaces
```

## Environment Overrides

Environment variables are applied on top of the YAML values after the file is loaded. This allows secrets (API keys, tokens) to be kept out of the config file and injected at runtime via the process environment or a secrets manager.

The naming convention follows the YAML key hierarchy with an uppercase prefix — consult `naoki.example.yaml` for the exact variable names. Common overrides:

| Purpose | Example variable |
|---|---|
| LLM API key | `NAOKI_LLM_API_KEY` |
| Issue tracker API key | `NAOKI_ISSUE_TRACKER_API_KEY` |
| Database path | `NAOKI_DATABASE_PATH` |

## Worker Lifecycle

```
load config
    │
    ▼
wire dependencies
(construct adapters → inject into pipeline)
    │
    ▼
start worker loop
    │
    ▼
poll job queue ──► no job ──► wait poll_interval ──┐
    │                                               │
    ▼ job dequeued                                  │
create workspace                                    │
    │                                               │
    ▼                                               │
run pipeline (6-phase)                              │
    │                                               │
    ▼                                               │
cleanup workspace ──────────────────────────────────┘
```

The worker loop is single-threaded by default (`max_concurrent_jobs: 1`). Each iteration dequeues one job, provisions an isolated workspace, runs the full ingestion → verification pipeline, then cleans up before polling again.

## Graceful Shutdown

The worker registers handlers for `SIGINT` and `SIGTERM`. On receipt of either signal:

1. The poll loop stops accepting new jobs.
2. Any in-progress pipeline run is allowed to finish (job draining).
3. Open resources (database connections, workspace locks) are released.
4. The process exits with a zero status if shutdown was clean.

Sending the signal a second time will force-terminate the process immediately.

Common operations are available via the `Makefile` at the repository root (e.g. `make run`, `make build`).
