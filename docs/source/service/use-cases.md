# Use-case reference

Every package under `core/application/usecases/` listed by domain. Each use case is a struct with a `NewUseCase(...)` constructor and a single `Execute(ctx, cmd) (Response, error)` method, in its own package with `command.go`, `response.go`, `use_case.go`, `use_case_test.go`.

For *why* the layout is that way, read [architecture.md](./architecture.md). This page is the index.

## accounts/

| Package | Purpose |
|---|---|
| `accounts/login` | Validate credentials, return session info via `AuthProvider`. |
| `accounts/register` | Create account row + AuthProvider identity. |
| `accounts/sendotp` | Issue an OTP via `AuthProvider`. |
| `accounts/verifyotp` | Verify the OTP, return session. |
| `accounts/finalize` | Final post-OTP setup (account → org assignment). |
| `accounts/listorganizations` | List orgs the account belongs to. |

## organizations / projects / trackers

| Package | Purpose |
|---|---|
| `projects/create` | Create a project under an org. |
| `projects/list` | List projects visible to the account. |
| `projects/get` | Fetch one project. |
| `projects/delete` | Delete a project (cascades through repository). |
| `projects/getcontext` | Read project state for evaluation prompts. |
| `projects/directives/{add,list,remove}` | Per-project directives (`COMMAND`, `CONVENTION`, `RULE`, `WORKFLOW`, `GUIDE`). |
| `trackers/{list,get,delete}` | Tracker aggregate read/delete. |

## tickets/

| Package | Purpose |
|---|---|
| `tickets/create` | Create a ticket inside a tracker. |
| `tickets/get` / `tickets/list` | Read. |
| `tickets/update` | Patch ticket fields. |
| `tickets/delete` | Delete a ticket. |
| `tickets/transition` | Run the status machine. Side-effect: enqueues `KindEvaluation` when moving to `TODO` *and* the ticket is "workable for Naoki" (assigned to Naoki agent + project has ≥1 repo link). Wraps a `WithTx` boundary across update + enqueue. |
| `tickets/labels/{add,remove,list}` | Label operations. |
| `tickets/relations/{add,remove,list}` | Parent / blocker / dependent edges. |
| `tickets/threads/{create,list}` | Conversation threads attached to a ticket. |
| `tickets/messages/{create,list}` | Messages within a thread. |

### tickets/evaluation/

The three-step pipeline orchestrated by the `evaluation` worker.

| Package | Purpose |
|---|---|
| `tickets/evaluation/process` | Build prompt, call `LLMClient`, return verdict / complexity / confidence. |
| `tickets/evaluation/apply` | Persist evaluation row + transition the ticket inside one `WithTx` block. Compensation would duplicate state, so apply errors are terminal. |
| `tickets/evaluation/publish` | Comment back on the ticket with the verdict. Idempotent: failure leaves the ticket in `Succeeded` with a publish note. |

## jobs/

| Package | Purpose |
|---|---|
| `jobs/enqueue` | Generic enqueue — wraps `JobQueue.Enqueue`, used by other use cases that need to queue inside a transaction. |
| `jobs/listbyticket` | Read-model for `GET /v1/jobs?ticket_id=…`. |
| `jobs/processllmrequest` | LLM dispatch entry point (placeholder). |

## naokifile/

The format-level use cases. Source-agnostic; the resolution and orchestration use cases live under `repos/`.

| Package | Purpose |
|---|---|
| `naokifile/resolve_for_repo` | Read NAOKIFILE bytes for one repository. Precedence: committed blob → database draft → `ErrNotFound`. Read-only. Surfaces a superseded draft when the blob wins. |
| `naokifile/build_image` | Validate → fingerprint → exists (cache hit?) → build → verify → publish. Cache hit short-circuits before invoking the builder. Verify failure aborts before publish so a bad image never lands in the registry. |

## repos/

Per-repository orchestration that composes `naokifile/`.

| Package | Purpose |
|---|---|
| `repos/evaluate` | Resolve → parse → build for one repo. Strict precedence: an invalid committed blob fails here without falling back to a draft. |
| `repos/enqueue_evaluation` | Enqueue a `NAOKIFILE_EVALUATION` job. Owns the idempotency-key shape (`repo:<id>:naokifile-evaluation[:suffix]`) and lock-key (`repo:<id>`) so callers cannot diverge. |
| `repos/propose_naokifile` | Single LLM completion that drafts a NAOKIFILE for a repository. Builds a curated snapshot (Dockerfile, package.json, …) bounded at 64 KB. Parses + validates the LLM output and re-marshals through the canonical parser before returning. `ErrInvalidDraft` signals "feed the raw draft + error back to the next attempt". |

## integrations/github/

| Package | Purpose |
|---|---|
| `integrations/github/startinstall` | Sign install state, return GitHub install URL. |
| `integrations/github/completeinstall` | Verify install state, persist the installation. |
| `integrations/github/listuserinstallations` | List installations visible to the user. |
| `integrations/github/listinstallationrepositories` | List repos in an installation. |
| `integrations/github/linkrepository` | Link a VCS repo to a Naoki project. Atomic with enqueueing the initial `NAOKIFILE_EVALUATION` job. |
| `integrations/github/listrepositorylinks` | Read-side. |
| `integrations/github/startuseroauth` | OAuth flow start (separate state secret from install). |
| `integrations/github/completeuseroauth` | OAuth flow finish, persist `vcs_user_identities`. |

### integrations/github/agentworkspace/

The execution-side workspace lifecycle. Used during job runs that need a clone.

| Package | Purpose |
|---|---|
| `agentworkspace/prepare` | Mint installation token, embed in clone URL, clone via `GitWorkspace`. |
| `agentworkspace/commit` | Stage + commit. |
| `agentworkspace/push` | Push (token re-embedded). |
| `agentworkspace/cleanup` | Remove the workspace dir. |

### integrations/github/webhooks/

| Package | Purpose |
|---|---|
| `webhooks/installationevent` | App install / suspend / delete events. |
| `webhooks/pushevent` | Default-branch push → enqueue `NAOKIFILE_EVALUATION` (per head SHA via `IdempotencySuffix`). |
| `webhooks/pullrequestevent` | PR lifecycle (planned). |

## Conventions

- **Domain naming, not channel naming.** Evaluation lives under `tickets/evaluation/`, not `jobs/evaluation/`. The fact that it runs as a queued job is an adapter detail.
- **Empty `Response{}` for void verbs.** Even delete and cleanup return `(*Response, error)` so the call shape is uniform across the codebase.
- **Local interfaces for orchestration.** Use cases that compose other use cases (e.g. `repos/evaluate`, `naokifileevaluation` worker) declare narrow interfaces *inside* their package and accept fakes in tests, instead of importing the concrete `*UseCase` type.
- **Sentinel errors at the use case.** When callers need to branch on outcome (e.g. `ErrNotFound`, `ErrInvalidDraft`), the sentinel is exported by the use case package itself and wrapped on return.
