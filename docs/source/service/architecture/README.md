# Service architecture

> **Status — in transition.** Hexagonal layers, module ownership, and “what goes where” at a high level remain here. **Application scaffold rules** (use case paths, `{prefix}_*` files, service `{group}/{service}/` layout, interfaces) are authoritative in [rules/usecases/](../rules/usecases/) (RUC) and [rules/services/](../rules/services/) (RSC). Sections below that describe `command.go` / `use_case.go` or shallow `usecases/<module>/<verb>/` paths describe **legacy code on `main`**, not new packages.

`source/service/` follows hexagonal (ports & adapters) architecture. The rule: dependencies point inward. The domain knows nothing about HTTP, Postgres, or GitHub — only the outermost layers do.

## Layers

```
┌───────────────────────────────────────┐
│  presentation/service/                │  HTTP server, DI wiring, config loading
├───────────────────────────────────────┤
│  adapters/                            │  Implementations of ports
│    httpapi/platform/                  │  HTTP handlers + route registration
│    repositories/*/postgresql/         │  Postgres-backed repository adapters
│    vcsprovider/github/                │  GitHub App VCS adapter
│    authprovider/supabase/             │  Supabase auth adapter
│    llmclient/*/                       │  LLM provider adapters
│    jobqueue/*/                        │  Job queue adapters
│    broadcastpublisher/supabase/        │  Realtime broadcast adapter
│    txmanager/postgresql/              │  Transaction coordinator
│    installstatesigner/hmac/           │  HMAC state signer
├───────────────────────────────────────┤
│  core/application/                    │  Use cases (command handlers)
├───────────────────────────────────────┤
│  core/ports/                          │  Go interfaces (input + output)
├───────────────────────────────────────┤
│  core/domain/                         │  Entities, value objects, domain services
└───────────────────────────────────────┘
```

## What goes where

### `core/domain/`

Pure Go — no I/O, no external packages beyond stdlib. Contains:
- Aggregates and entities (ticket, project, organization, vcs installation…)
- Value objects with invariants enforced in their constructors or methods
- Domain services that orchestrate multi-entity logic (e.g. `TransitionService`)
- Domain events (defined here; dispatched by the application layer)

**Do not** import from any other layer here.

### `core/ports/`

Go interfaces only — no implementations. Split into:
- `input/` — request-scope contracts such as `CurrentOrganization` and `ScopeContext`
- `output/` — dependencies the core calls out to (repositories, VCS, auth, LLM…)

Adding a new external dependency means adding an output port here first, then implementing it in `adapters/`.

Use-case entry contracts live in `core/application/interfaces/`.

### `core/application/`

Use cases and services. Each use case lives in its own package under `usecases/{module}/{resources|capabilities}/{subject}/{usecase}/` — grouped by **domain concept**, not by delivery channel. Evaluation lives under `usecases/tickets/capabilities/ticketsevaluation/` because the concept is "evaluating a ticket"; the fact that it runs as a queued job is an adapter-level detail.

Each **new** use case package exposes five files: `{prefix}_command.go`, `{prefix}_execute.go`, `{prefix}_response.go`, `{prefix}_test.go`, `{prefix}_usecase.go`. Optional `library/` holds port-free mechanics only. See [RUC-02](../rules/usecases/ruc-02-package-scaffold.md).

The `Execute` signature is **always** `Execute(ctx context.Context, cmd Command) (Response, error)` — even for verbs that produce no payload (e.g. delete, cleanup, push). In that case `Response` embeds `UseCaseBaseResponse` with no extra fields. Returning a struct (instead of just `error`) keeps the shape uniform across the codebase, leaves room to add fields without breaking callers, and makes the HTTP layer's empty-response handling the same everywhere.

Each use case is a struct with injected output port dependencies (repositories, VCS providers, signers…) supplied via a `NewUseCase(...)` constructor. Use cases:
- Call domain constructors and services
- Read/write through output ports
- Dispatch domain events
- Never touch HTTP, SQL, or GitHub directly

### `adapters/`

One directory per integration concern. Each adapter implements one or more output ports. Rules:
- Accept only domain types at their boundaries (not HTTP request structs)
- No business logic — translate between domain and external representation only
- Adapters do **not** call each other; use cases orchestrate via ports

The service has **two** driving adapters, not one:

- **`adapters/httpapi/platform/`** — inbound HTTP. Handlers parse HTTP requests, call use cases, serialize responses. Route registration is centralized in `routes.go`.
- **`adapters/workers/`** — inbound job-queue poller. The pool claims jobs, dispatches to per-kind handlers, and those handlers translate a claimed job into a use-case call. Workers are **adapters**, not use cases: they contain no business logic, they only bridge "a job arrived" to "run this use case".

### `presentation/service/`

The composition root. Reads environment/config, instantiates all adapters, wires use cases, registers routes, and starts the HTTP server. This is the only place that knows the concrete types of everything. **No business logic here.**

## Adding a new feature

1. **Domain first**: add or extend entities/value objects in `core/domain/` if new concepts are needed.
2. **Module**: place the use case under the correct module directory (`usecases/{module}/{resources|capabilities}/{subject}/{usecase}/`). New module checklist: [modules.md](./modules.md).
3. **Port**: add the output interface to `core/ports/output/` if the feature needs a new external dependency.
4. **Use case**: add a new package in `core/application/usecases/{module}/{resources|capabilities}/{subject}/{usecase}/` with the five `{prefix}_*` files from [RUC-02](../rules/usecases/ruc-02-package-scaffold.md). `Execute` must return `(Response, error)` — embed `UseCaseBaseResponse` even when there is no payload. If the logic is needed by multiple modules, extract it into a service under `core/application/services/{group}/{service}/` instead.
5. **Adapter**: implement the port in `adapters/`. Add the repository method, external API call, etc.
6. **HTTP handler**: add a handler in `adapters/httpapi/platform/handlers/`, register the route in `routes.go`.
7. **Wire**: inject the new adapter in `presentation/service/internal/bootstrap/wire/` or register it in `composition/`.

Keep each step minimal — do not let HTTP details leak into use cases, or business logic leak into handlers.

## Multi-module Go setup

`source/service/` is intentionally split into multiple `go.mod` files (one per adapter and one for each core layer). This enforces compile-time import boundaries — a domain package literally cannot import an adapter package because they're in different modules with no declared dependency.

The test runner (`scripts/service/test`) discovers Go modules across the configured source roots and runs their tests in parallel.
