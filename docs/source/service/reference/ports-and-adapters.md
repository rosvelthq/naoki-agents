# Ports & adapters catalog

Single reference for every interface in `core/ports/` and the adapter(s) that implement it. Use this when you need to find *who talks to what*.

The rule is the architecture rule: ports live in `core/`, adapters in `adapters/`, and use cases depend on the port — never on the adapter package.

## Output ports — outbound dependencies

The core calls these. The adapter implements them.

### Persistence

| Port (`core/ports/output/`) | Implementations | Talks to | Purpose |
|---|---|---|---|
| `JobQueue` | `adapters/jobqueue/jobmachine` over `services/jobmachine/{postgres,memory}` | Postgres `orc_jobs` or in-process | Enqueue / Claim / Complete / Fail / Snooze / Cancel. See [job-queue.md](./job-queue.md). |
| `TxManager` | `adapters/txmanager/postgresql` | Postgres | `Begin(ctx)` returns a transaction and its context. The transaction exposes `Commit` and `Rollback`. |
| `AccountRepository` | `adapters/repositories/accountrepository/postgresql` | Postgres `accounts` | Account CRUD + identity lookup. |
| `OrganizationRepository` | `adapters/repositories/organizationrepository/postgresql` | Postgres `organizations`, `account_organizations` | Org + membership. |
| `ProjectRegistry` | `adapters/repositories/projectrepository/postgresql` | Postgres `projects`, `directives` | Projects, directives, repo links read-side. |
| `TicketRepository` | `adapters/repositories/ticketrepository/postgresql` | Postgres `tickets` and child tables | Ticket CRUD, threads, messages, labels, relations. `ListByProjectAndStatuses` — all tickets in a project matching given statuses (any tracker); used by `dependencyanalyzer` for active peers. |
| `TicketTrackerRepository` | `adapters/repositories/tickettrackerrepository/postgresql` | Postgres `ticket_trackers` | Tracker aggregate. |
| `TicketEventRepository` | `adapters/repositories/ticketeventrepository/postgresql` | Postgres `tkt_events` | Append-only ticket events, including `EVALUATED`. |
| `RepoImageBuildRepository` | `adapters/repositories/repoimagebuildrepository/postgresql` | Postgres `repo_image_builds` | One row per (repo, fingerprint); records image build outcomes. |
| `NaokifileRepository` | `adapters/repositories/naokifilerepository/postgresql` | Postgres `virtual_naokifiles` | Database-stored NAOKIFILE drafts (the "virtual" source). |
| `VCSInstallationRepository` | `adapters/repositories/vcsinstallationrepository/postgresql` | Postgres `vcs_installations` | GitHub App install catalog. |
| `VCSRepositoryRepository` | `adapters/repositories/vcsrepositoryrepository/postgresql` | Postgres `vcs_repositories` | Native repo identity (id, full_name, default_branch). |
| `VCSRepositoryLinkRepository` | `adapters/repositories/vcsrepositorylinkrepository/postgresql` | Postgres `vcs_links` | Naoki project ↔ VCS repo links. |
| `VCSUserIdentityRepository` | `adapters/repositories/vcsuseridentityrepository/postgresql` | Postgres `vcs_user_identities` | Per-account VCS user identity (OAuth result). |

### VCS / Auth

| Port | Implementations | Talks to | Purpose |
|---|---|---|---|
| `AuthProvider` | `adapters/authprovider/supabase`, `adapters/authprovider/mock` | Supabase Auth (JWKS) | Validate JWT → `Account`, sync new identities. |
| `VCSProvider` | `adapters/vcsprovider/github` | GitHub REST API | Repo / PR / branch / commit / tree ops. Per-installation token. `ListOpenPullRequests` (+ `ListOpenPROpts.HeadBranchPrefix`) — open PRs filtered by head branch; used by `dependencyanalyzer` to load file paths from Naoki execution branches (`naoki/exec/{ticketId}/…`). |
| `VCSProviderRegistry` | `adapters/vcsprovider/github` | GitHub | `ForInstallation(id)` returns a token-scoped `VCSProvider`. |
| `VCSAppClient` | `adapters/vcsprovider/github` | GitHub (App JWT) | App-level calls (list installations, mint install tokens). |
| `VCSUserOAuthClient` | `adapters/vcsprovider/github` | GitHub (OAuth) | User-scoped calls during install / OAuth flow. |
| `InstallStateSigner` | `adapters/installstatesigner/hmac` | — (HMAC-SHA256) | Signs install-flow `state` param. |
| `OAuthStateSigner` | `adapters/installstatesigner/hmac` | — | Signs OAuth `state` param. Different secret from webhook secret. |
| `BillingProvider` | `adapters/billingprovider/{stripe,noop,mock}` | Stripe Billing | Customer, Checkout, Portal, seat quantity. Noop when billing is disabled. |

### Runtime / I/O

| Port | Implementations | Talks to | Purpose |
|---|---|---|---|
| Ecosystem runtime | `source/services/ecosystem/` | Docker, in-memory mock, or remote MicroVM node | Provision, run, and tear down environments. |
| `ImageBuilder` | `adapters/imagebuilder/` | `localregistry` / `docker`, `microvm`, `codebuild`, or the default ECS stub | Materialize a `naokifile.Image` into an OCI image: Exists / Build / Verify / Publish. Fingerprint-keyed cache. |
| `BroadcastPublisher` | `adapters/broadcastpublisher/supabase` | Supabase Realtime | Realtime broadcast plumbing; dispatch into use cases not yet wired everywhere. |

### LLM / NAOKIFILE

| Port | Implementations | Talks to | Purpose |
|---|---|---|---|
| `LLMClient` | `adapters/llmclient/{gemini,anthropic,deepseek,openai,mock}` | Provider HTTP API or in-memory | `Complete` / `SendMessage`. Wired by `presentation/.../llmregistry` from `EXTERNALS:LLMS_ENUM` + per-connection `ADAPTER` (and legacy `EXTERNALS__{VENDOR}__*` keys). Strict model refs: `{connection}/{api-model}`. |
| `NaokifileBlobReader` | `adapters/naokifileblobreader/github` | GitHub Contents API | Reads the committed `NAOKIFILE` blob from a repo's default branch. |
| `NaokifileParser` | `adapters/naokifileparser/yaml` | — (in-process YAML) | `Parse` (bytes → struct + canonical bytes) and `Marshal` (struct → canonical bytes). Idempotent round-trip. |
| `SchemaStore` | (in-process) | — | JSON schema catalog for ticket evaluations. |

### Sentinel errors

Adapters surface these so use cases can branch on `errors.Is`:

| Error | Meaning |
|---|---|
| `output.ErrNoJob` | Queue has no claimable job; pool backs off. |
| `output.ErrNaokifileNotFound` | Virtual repo has no row. |
| `output.ErrNaokifileBlobNotFound` | Repo blob missing on default branch. |
| `output.ErrFileNotFound` | VCS file lookup miss. |
| `output.ErrRuntimeUnavailable` | Container runtime unreachable — crash-class (retried). |
| `output.ErrResourceExhausted` | Host can't satisfy resource limits — crash-class. |
| `output.ErrInfrastructure` | Transient provider/infra failure (timeout, 429, 5xx) — crash-class. |

Crash-class set: [error-handling.md](./error-handling.md).

## Input ports — what drives the core

These are the use-case entry points called from driving adapters (HTTP handlers, workers).

| Port (`core/ports/input/`) | Used by | Purpose |
|---|---|---|
| `EnqueueJob` | `services/ticketmove`, `usecases/vcs/repositories/link` | Queue a job inside a transaction. |
| `GetProjectContext` | (placeholder for evaluation) | Fetch project state for the LLM prompt. |
| `ProcessLLMRequest` | (placeholder) | LLM dispatch entry point. |

In practice most use cases are called directly through their `*UseCase` struct rather than through an `input` interface — input ports are reserved for the cases where two callers need to share a contract.

## Application services (not ports)

Shared orchestration under `core/application/services/` is wired in
`presentation/service/internal/bootstrap/wire/workers.go`. Services depend on
output ports, not adapters.

| Service | Path | Outbound ports | Called from |
|---|---|---|---|
| `dependencyanalyzer` | `core/application/services/dependencyanalyzer/` | `TicketRepository`, `TicketTrackerRepository`, `VCSRepositoryLinkRepository`, `VCSInstallationRepository`, `VCSProviderRegistry`, `TicketEventRepository`, plus `ticketmove.TicketMoveService` and ticket event append for apply | `ticketmove` (`InProgressGuard` before manual `IN_PROGRESS`); execution process (`PreflightCheck`); execution publish (`PostPublishCheck`). See [run-ticket-execution.md](../flows/jobs/run-ticket-execution.md) and [business-rules.md](../domain/business-rules.md). |

## Driving adapters

The two ways the core gets called.

| Adapter | Inbound trigger | Calls |
|---|---|---|
| `adapters/httpapi/platform/` | HTTP requests from clients, GitHub webhooks | Use cases under `core/application/usecases/`. Routes registered in `routes.go`. |
| `adapters/workers/` | `JobQueue.Claim` returning a row | Per-`job.Kind` handlers (see [workers.md](./workers.md)). |

Both are adapters: they translate an external event into a use-case call and back. They contain no business logic.

## Adding a new port

1. Define the interface in `core/ports/output/<name>.go`. Include sentinel errors and `Err…` exports if call sites need to branch on them.
2. Add the implementation under `adapters/<name>/<flavor>/`. Each leaf has its own `go.mod`.
3. Wire it in the appropriate file under `presentation/service/internal/bootstrap/wire/`.
4. Use cases depend on the *port*, not on the adapter package.

If the port is *only* used by one use case, that's still the right shape: it makes the use case unit-testable with a fake.
