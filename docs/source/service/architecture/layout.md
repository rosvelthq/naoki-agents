# Source layout

> **Status — in transition.** Directory map and adapter inventory below stay useful. Use case and service **scaffold** (depth, file names, prefixes, `{group}/`) → [rules/usecases/](../rules/usecases/) and [rules/services/](../rules/services/). The four-file `command.go` / `use_case.go` blocks describe **legacy packages**, not new code.

Directory guide for `source/service/`. Layer rules and “what goes where” at a high level: [README.md](./README.md).

**Dependencies point inward** — enforced by one `go.mod` per leaf package so `core/domain` cannot import adapters.

```
source/service/
├── core/
│   ├── domain/         pure business rules, no I/O
│   ├── ports/          Go interfaces (input and output)
│   ├── application/
│   │   ├── interfaces/ contract types shared across use cases
│   │   ├── services/   cross-module coordination and reusable domain logic
│   │   ├── usecases/   one package per {module}/{resources|capabilities}/{subject}/{usecase}
│   │   └── library/    shared mechanics (tools, broadcast, tracing, pushdispatch, …)
│   └── jobs/           job payload contracts shared by use cases + workers
│
├── adapters/
│   ├── httpapi/platform/    inbound HTTP (routes, handlers, OpenAPI)
│   ├── workers/             inbound job-queue poller + per-kind handlers
│   ├── repositories/        outbound Postgres repositories (one per aggregate)
│   ├── jobqueue/jobmachine/ outbound job queue (bridge over services/jobmachine)
│   ├── vcsprovider/github/  outbound GitHub client
│   ├── llmclient/           outbound LLM clients (anthropic, openai, gemini, deepseek, openaicompat, mock)
│   ├── authprovider/        outbound auth (supabase, mock)
│   ├── environments/        outbound environment runtime (docker, mock)
│   ├── previewproxy/        environment/workbench HTTP proxy
│   ├── txmanager/postgresql/outbound transaction manager
│   ├── installstatesigner/  outbound HMAC signer for OAuth state
│   ├── broadcastpublisher/  outbound realtime broadcasts (supabase)
│   ├── emailsender/smtp/    outbound email
│   ├── imagebuilder/        outbound repo image builds (ecs, localregistry)
│   ├── imagesmoker/         image smoke-test runner
│   ├── logging/             outbound loggers (slog, postgres, cloudwatch)
│   ├── naokifileblobreader/ outbound NAOKIFILE blob reads (github)
│   ├── naokifileparser/     NAOKIFILE parsing (yaml)
│   ├── permissionenforcer/  permission policy adapter
│   ├── webfetch/            outbound web fetch (readability)
│   └── websearch/           outbound web search (brave, tavily)
│
├── infrastructure/
│   ├── postgresql/          shared Postgres client
│   ├── di/                  reflection DI container (scopes, lifetimes)
│   └── retry/               shared LLM HTTP retry + streaming-safe HTTP client
│
├── presentation/
│   └── service/             composition root: main.go + bootstrap wiring
│
└── manifests/               deployment manifests
```

There is no shared code package: `source/shared/` holds only a scaffold README (the package was removed). LLM HTTP retry lives in `infrastructure/retry/`.

## `core/domain/`

Key packages:
- `ticket/` — `Ticket`, `Status`, `Complexity`, `Confidence`, `Relation`, `Thread`, `Message`, `Label`, `Evaluation`, `MoveCommand`, and `Ticket.ApplyMove` for status/agentic invariants. Cascade propagation lives in `services/ticketmove`.
- `project/` — `Project`, `Directive`.
- `organization/`, `auth/`, `agent/`, `tickettracker/`.
- `vcs/` — `Installation`, `UserIdentity`.
- `job/` — `Job`, `Kind`, `Status`. Owns the queue-agnostic shape of a job.

### `core/ports/`

Go interfaces. Two subfolders:
- `input/` — ambient request-scope contracts (`CurrentOrganization`, `ScopeContext`), seeded per request/job and consumed mostly by org-scoped repositories. These are **not** use-case entry points: the entry contract of the application is `interfaces.UseCase[C, R]` (HTTP handlers) and `interfaces.WorkerHandler` (workers), both in `core/application/interfaces/`.
- `output/` — external dependencies the core calls out to: `JobQueue`, `TicketRepository`, `VCSProvider`, `VCSProviderRegistry`, `LLMClient`, `AuthProvider`, `TxManager`, `EnvironmentsProvider`, `BroadcastPublisher`, and one repository port per aggregate.

Adding a new external dependency **always** means adding an outbound port here first.

### `core/application/usecases/`

One package per `{module}/{resources|capabilities}/{subject}/{usecase}/`, grouped by module. Each **new** package has exactly five files:

```
{prefix}_command.go    input DTO (embeds UseCaseBaseCommand)
{prefix}_execute.go    Execute + private orchestration
{prefix}_response.go   output DTO (embeds UseCaseBaseResponse)
{prefix}_test.go       unit tests (package {usecase}_test)
{prefix}_usecase.go    struct with deps + NewUseCase
```

Optional `library/` for port-free mechanics. `helpers/` is forbidden. Grouped by domain, not delivery channel (`tickets/capabilities/ticketsevaluation/`, not `jobs/evaluation/`). Full package index: [../reference/use-cases.md](../reference/use-cases.md).

### `core/application/services/`

Cross-module coordination or reusable domain logic called by multiple consumers. New services live at `services/{group}/{service}/` ([RSC-01](../rules/services/rsc-01-service-placement.md)):

- `services/billing/entitlements` — package + override snapshot and COUNT checks.
- `services/billing/subscriptions` — local Free ensure and Stripe subscription convergence.
- `services/projects` — runtime env resolution (vault + per-job overrides → env map) and declared-requirements aggregation.
- `services/ticketmove` — ticket moves, cascades, evaluation enqueue.
- `services/workspace` — NAOKIFILE blob resolver (repo blob > database draft).
- `services/jobdispatch` — application enqueue: `JobDispatchService` + `library/jobenqueue/<kind>/`.
- `services/authprovision` — auth provider orchestration.
- `services/logging` — logger group builders.

Services sit between use cases and ports. They exist to share logic that would otherwise cause usecase→usecase coupling across module boundaries. Port-free mechanics live in `{service}/library/` or `core/application/library/`, never `helpers/`.

### `core/application/library/`

Shared application mechanics with no inbound `Execute` entry point:

- `library/tools/` — agent-loop tool catalog and namespaces
- `library/broadcast/` — broadcast envelopes and job decorators
- `library/agentloop/` — ticket-loop wiring around tools
- `library/tracing/` — context log fields (`WithFields`, `LoggerFromContext`)
- `library/pushdispatch/` — in-memory GitHub push queue (wired from presentation)

Private helpers for a single use case or service live under `usecases/.../library/` or `services/.../library/`, not here.

### `adapters/httpapi/platform/`

The inbound HTTP adapter. `routes.go` registers every route. Handlers parse requests, call use cases, serialize responses. The OpenAPI spec lives at `adapters/httpapi/platform/docs/openapi.yaml` and is authoritative.

### `adapters/workers/`

Inbound job-queue adapter (`pool.go`, per-`Kind` handlers). Details: [../reference/workers.md](../reference/workers.md).

### `adapters/repositories/<aggregate>/postgresql/`

One folder per repository port. All PostgreSQL-backed. Repositories accept and return **domain types**, never HTTP DTOs or raw rows at their boundaries.

### `adapters/jobqueue/jobmachine/`

The `JobQueue` adapter: the port over the `services/jobmachine` queue service (Postgres or memory driver). Queue contract: [../reference/job-queue.md](../reference/job-queue.md).

### `adapters/environments/`

- `docker/` — [output.EnvironmentsProvider] backed by the Docker daemon (Docker Desktop / colima on macOS, Docker on Linux). ECS is the planned production sibling on the same port.
- `mock/` — in-memory provider for local dev / CI without a real daemon.

### `adapters/vcsprovider/github/`

GitHub App client. Owns both app-level JWT auth and per-installation token minting, plus the scoped provider registry (one provider per installation so calls use the right token). Covers issues, pull requests, reviews, branches, commits, and the user-OAuth flow.

### `adapters/llmclient/`

One subfolder per provider (`anthropic/`, `openai/`, `gemini/`, `deepseek/`, `openaicompat/`, `mock/`) plus the `retry/` decorator. Bootstrap registers providers based on env vars and falls back to `mock` if no API key is present.

### `adapters/authprovider/supabase/`

Validates Supabase JWTs via JWKS, extracts claims, loads or creates the matching `accounts` row. A `mock/` variant accepts any token for local dev.

### `adapters/txmanager/postgresql/`

Single interface: `WithTx(ctx, fn)`. Used when a use case needs two writes to land atomically — most importantly the ticket transition + enqueue pair.

### `adapters/installstatesigner/hmac/`

Signs and verifies the `state` parameter in GitHub install and OAuth flows. HMAC, short TTL, separate secret from the webhook secret.

### `adapters/broadcastpublisher/supabase/`

Domain event bus backed by Supabase Realtime. Plumbing is in place; event dispatch is not yet wired into use cases.

### `infrastructure/postgresql/`

The shared Postgres client. Exposes a `Conn(ctx)` that returns either the underlying `*sql.DB` or a transaction-bound connection, so repositories can be written once and work both inside and outside a `WithTx` block.

### `presentation/service/`

The composition root. This is the **only** place that knows the concrete type of everything. Reads config from env, instantiates adapters, wires use cases, registers routes, starts the HTTP server and the worker pool. No business logic — if you are tempted to put an `if` here that affects behavior, it belongs in a use case.

- `main.go` — entry point.
- `internal/bootstrap/bootstrap.go` — DI wiring.
- `internal/bootstrap/config.go` — env loading.
- `e2e/` — integration tests (its own module).

## Multi-module layout

Each leaf package has its own `go.mod`. That is deliberate: `core/domain` literally cannot import from `adapters/` because they are in separate modules with no dependency declared. Those hard boundaries live in each `go.mod`'s `require` + `replace` block (every inter-module edge is a local-path `replace`), and CI enforces them per module — lint, rulecheck, tests and modtidy all run one module at a time, so a module that builds locally but is missing a `require` still fails CI. The test runner (`scripts/service/test`) discovers every module and runs them in sequence.

A `go.work` at the repo root is **optional dev-local convenience** — it is gitignored, never committed, because nothing in the pipeline depends on it. Generate one when you want repo-wide commands or gopls workspace mode in an editor:

```
go work init && go work use -r .   # dev-local, gitignored
```

With it, repo-wide commands work from anywhere in the tree:

```
go build naokiagents/service/...   # build everything
go vet naokiagents/service/...     # vet everything
```

(`go build ./...` from the repo root does **not** work — the root is not itself a module; use the module-path pattern above, or build per module.) gopls also picks up the workspace, so cross-module navigation and rename work in editors. Note the workspace can mask a missing `require` in an individual `go.mod` (it resolves any listed module), which is exactly why CI builds per module rather than through the workspace.

When you add a new adapter or use case, add a `go.mod` for it and a `replace` directive pointing at its dependencies (and `go work use <dir>` if you keep a local workspace). Follow the pattern of a neighboring package. Keep everything tidy with `go run -C scripts/service/modtidy .`.
