# Source layout

A directory-by-directory guide to `source/service/`. Use this to find where a piece of code lives and where new code should go.

The rule of the layout mirrors the rule of the architecture: **dependencies point inward**. Anything outside `core/` can import from `core/`; nothing inside `core/` can import from outside it. This is enforced at compile time by splitting the service into multiple Go modules (one `go.mod` per leaf package).

```
source/service/
├── core/
│   ├── domain/         pure business rules, no I/O
│   ├── ports/          Go interfaces (input and output)
│   ├── application/
│   │   ├── usecases/   one package per <domain>/<verb>, grouped by module
│   │   ├── services/   cross-module coordination and reusable domain logic
│   │   ├── interfaces/ contract types shared across use cases
│   │   └── workers/    (legacy; workers live in adapters/workers)
│   └── jobs/           job payload contracts shared by use cases + workers
│
├── adapters/
│   ├── httpapi/platform/    inbound HTTP (routes, handlers, OpenAPI)
│   ├── workers/             inbound job-queue poller + per-kind handlers
│   ├── repositories/        outbound Postgres repositories
│   ├── jobqueue/postgresql/ outbound job queue
│   ├── vcsprovider/github/  outbound GitHub client
│   ├── llmclient/           outbound LLM clients (deepseek, openai, mock)
│   ├── authprovider/        outbound auth (supabase, mock)
│   ├── container/           outbound container runtime (docker, mock)
│   ├── gitworkspace/shell/  outbound git CLI wrapper
│   ├── txmanager/postgresql/outbound transaction manager
│   ├── installstatesigner/  outbound HMAC signer for OAuth state
│   └── eventchannel/        outbound event bus (supabase realtime)
│
├── infrastructure/
│   └── postgresql/          shared Postgres client
│
├── presentation/
│   └── service/             composition root: main.go + bootstrap wiring
│
├── manifests/               deployment manifests (future)
└── shared/                  cross-cutting helpers (retry, classify)
```

## What goes where

### `core/domain/`

Aggregates, entities, value objects, and domain services. Pure Go, stdlib only. If a rule is true regardless of how the app is delivered (HTTP? CLI? worker?), it belongs here.

Key packages:
- `ticket/` — `Ticket`, `Status`, `Complexity`, `Confidence`, `Relation`, `Thread`, `Message`, `Label`, `Evaluation`, and the `TransitionService` that runs cascade rules.
- `project/` — `Project`, `Directive`.
- `organization/`, `auth/`, `agent/`, `tickettracker/`.
- `vcs/` — `Installation`, `UserIdentity`.
- `job/` — `Job`, `Kind`, `Status`. Owns the queue-agnostic shape of a job.

### `core/ports/`

Go interfaces. Two subfolders:
- `input/` — use-case entry points (what HTTP handlers and workers call).
- `output/` — external dependencies the core calls out to: `JobQueue`, `TicketRepository`, `VCSProvider`, `VCSProviderRegistry`, `LLMClient`, `AuthProvider`, `TxManager`, `ContainerRuntime`, `GitWorkspace`, `EventChannel`, and one repository port per aggregate.

Adding a new external dependency **always** means adding an outbound port here first.

### `core/application/usecases/`

One package per `<domain>/<verb>/`, grouped by module. Each package has exactly four files:

```
command.go         input DTO
response.go        output DTO (or empty struct Response{})
use_case.go        struct with deps + Execute(ctx, cmd) (*Response, error)
use_case_test.go   unit tests
```

Grouped by domain, not by delivery channel. Evaluation lives under `tickets/evaluation/` even though it runs as a job, because the domain concept is "evaluating a ticket". Job plumbing is an adapter concern.

Current use-case families by module:

- **identity/** — `login`, `register`, `sendotp`, `verifyotp`, `finalize`.
- **organizations/** — `list`.
- **projects/** — `create`, `list`, `get`, `delete`, `directives/{add,list,remove}`, `envs/{delete,list,upsert,envstest}`, `secrets/{delete,list,secretstest,upsert}`, `projecterrs`.
- **tickets/** — `create`, `get`, `list`, `update`, `delete`, plus subtrees for `trackers/{delete,get,list}`, `labels`, `relations`, `threads`, `messages`, `codereview/{apply,process,publish}`, `decomposition/{apply,process}`, `evaluation/{apply,process,publish}`, `execution/{apply,process,publish,tools}`.
- **vcs/** — `installations/{complete,start,list}`, `oauth/{complete,start}`, `repositories/{link,list_installation,list_links}`, `agentworkspace/{prepare,commit,push,cleanup,workspacepath}`, `webhooks/{installation,issuecomment,pullrequest,prreviewcomment,prreview,push}`.
- **workspace/** — `build_image`, `smoke_image`, `persist_virtual_draft`, `evaluate_repo`, `propose_naokifile`, `bootstrap`, `helpers`, `posix_shell_steps`.
- **orchestrator/** — `enqueue`, `listbyticket`.

### `core/application/services/`

Cross-module coordination or reusable domain logic called by multiple consumers:

- `services/projects` — runtime env resolution (vault + per-job overrides → env map) and declared-requirements aggregation.
- `services/tickets` — ticket lifecycle state machine.
- `services/workspace` — NAOKIFILE blob resolver and evaluation job enqueue.
- `services/auth` — auth provider orchestration.
- `services/logging` — logger group builders.
- `services/orchestration` — job dispatcher + claim loop.

Services sit between use cases and ports. They exist to share logic that would otherwise cause usecase→usecase coupling across module boundaries.

### `adapters/httpapi/platform/`

The inbound HTTP adapter. `routes.go` registers every route. Handlers parse requests, call use cases, serialize responses. The OpenAPI spec lives at `adapters/httpapi/platform/docs/openapi.yaml` and is authoritative.

### `adapters/workers/`

The inbound job-queue adapter. Structure:

- `pool.go` — generic worker pool. Registers handlers per `job.Kind`, polls `JobQueue.Claim`, dispatches.
- `handler.go` — handler interface: `Kind() job.Kind`, `Handle(ctx, job) (HandlerResult, error)`.
- `evaluation/handler.go` — orchestrates `process` → `apply` → `publish` use cases.
- `evaluation/reaper.go` — scheduled sweep of leaked containers and workspace dirs.
- `codereview/`, `decomposition/`, `execution/`, `naokifileevaluation/` — per-kind handlers.

Workers are adapters. They translate a claimed job into a use-case call. They do not contain business logic.

### `adapters/repositories/<aggregate>/postgresql/`

One folder per repository port. All PostgreSQL-backed. Repositories accept and return **domain types**, never HTTP DTOs or raw rows at their boundaries.

### `adapters/jobqueue/postgresql/`

The only production implementation of the `JobQueue` port. The claim query uses `FOR UPDATE SKIP LOCKED` plus a `NOT EXISTS` subquery for lock-key mutual exclusion. Details in [flows/job-queue.md](./flows/job-queue.md).

### `adapters/container/`

- `docker/` — local container runtime backed by the Docker daemon (Docker Desktop / colima on macOS, Docker on Linux). The plan target for production is ECS, wired as a sibling adapter against the same port.
- `mock/` — no-op runtime for local dev / CI without a real container daemon.

### `adapters/vcsprovider/github/`

GitHub App client. Owns both app-level JWT auth and per-installation token minting, plus the scoped provider registry (one provider per installation so calls use the right token). Covers issues, pull requests, reviews, branches, commits, and the user-OAuth flow.

### `adapters/llmclient/`

One subfolder per provider (`deepseek/`, `openai/`, `mock/`). Bootstrap picks one based on env vars and falls back to `mock` if no API key is present.

### `adapters/authprovider/supabase/`

Validates Supabase JWTs via JWKS, extracts claims, loads or creates the matching `accounts` row. A `mock/` variant accepts any token for local dev.

### `adapters/txmanager/postgresql/`

Single interface: `WithTx(ctx, fn)`. Used when a use case needs two writes to land atomically — most importantly the ticket transition + enqueue pair.

### `adapters/installstatesigner/hmac/`

Signs and verifies the `state` parameter in GitHub install and OAuth flows. HMAC, short TTL, separate secret from the webhook secret.

### `adapters/eventchannel/supabase/`

Domain event bus backed by Supabase Realtime. Plumbing is in place; event dispatch is not yet wired into use cases.

### `infrastructure/postgresql/`

The shared Postgres client. Exposes a `Conn(ctx)` that returns either the underlying `*sql.DB` or a transaction-bound connection, so repositories can be written once and work both inside and outside a `WithTx` block.

### `presentation/service/`

The composition root. This is the **only** place that knows the concrete type of everything. Reads config from env, instantiates adapters, wires use cases, registers routes, starts the HTTP server and the worker pool. No business logic — if you are tempted to put an `if` here that affects behavior, it belongs in a use case.

- `main.go` — entry point.
- `internal/bootstrap/bootstrap.go` — DI wiring.
- `internal/bootstrap/config.go` — env loading.
- `e2e/` — integration tests (its own module).

### `shared/`

Cross-cutting helpers: exponential backoff retry, crash-class error classification. No domain knowledge.

## Multi-module layout

Each leaf package has its own `go.mod`. That is deliberate: `core/domain` literally cannot import from `adapters/` because they are in separate modules with no dependency declared. The test runner (`scripts/service/test`) discovers every module and runs them in sequence.

When you add a new adapter or use case, you usually add a `go.mod` for it and a `replace` directive pointing at its dependencies. Follow the pattern of a neighboring package.
