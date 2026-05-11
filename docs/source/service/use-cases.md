# Use-case reference

Every package under `core/application/usecases/` listed by domain. Each use case is a struct with a `NewUseCase(...)` constructor and a single `Execute(ctx, cmd) (Response, error)` method, in its own package with `command.go`, `response.go`, `use_case.go`, `use_case_test.go`.

For *why* the layout is that way, read [architecture.md](./architecture.md). This page is the index.

## identity/

| Package | Purpose |
|---|---|
| `identity/login` | Validate credentials, return session info via `AuthProvider`. |
| `identity/register` | Create account row + AuthProvider identity. |
| `identity/sendotp` | Issue an OTP via `AuthProvider`. |
| `identity/verifyotp` | Verify the OTP, return session. |
| `identity/finalize` | Final post-OTP setup (account → org assignment). |

## organizations/

| Package | Purpose |
|---|---|
| `organizations/list` | List orgs the account belongs to. |

## projects/

| Package | Purpose |
|---|---|
| `projects/create` | Create a project under an org. |
| `projects/list` | List projects visible to the account. |
| `projects/get` | Fetch one project. |
| `projects/delete` | Delete a project (cascades through repository). |
| `projects/directives/{add,list,remove}` | Per-project directives (`COMMAND`, `CONVENTION`, `RULE`, `WORKFLOW`, `GUIDE`). |
| `projects/envs/{delete,list,upsert,envstest}` | Per-project environment variables backing WORKFLOWS.RUNTIME. |
| `projects/secrets/{delete,list,secretstest,upsert}` | Per-project secret references resolved via the vault. |
| `projects/projecterrs` | Shared sentinel errors for the projects module. |

## tickets/

| Package | Purpose |
|---|---|
| `tickets/create` | Create a ticket inside a tracker. |
| `tickets/get` / `tickets/list` | Read. |
| `tickets/update` | Patch ticket fields. |
| `tickets/delete` | Delete a ticket. |
| `tickets/labels/{add,remove,list}` | Label operations. |
| `tickets/relations/{add,remove,list}` | Parent / blocker / dependent edges. |
| `tickets/threads/{create,list}` | Conversation threads attached to a ticket. |
| `tickets/messages/{create,list}` | Messages within a thread. |

### tickets/trackers/

| Package | Purpose |
|---|---|
| `tickets/trackers/{list,get,delete}` | Tracker aggregate read/delete. |

### tickets/evaluation/

The three-step pipeline orchestrated by the `evaluation` worker.

| Package | Purpose |
|---|---|
| `tickets/evaluation/process` | Build prompt, call `LLMClient`, return verdict / complexity / confidence. |
| `tickets/evaluation/apply` | Persist evaluation row + transition the ticket inside one `WithTx` block. Compensation would duplicate state, so apply errors are terminal. |
| `tickets/evaluation/publish` | Comment back on the ticket with the verdict. Idempotent: failure leaves the ticket in `Succeeded` with a publish note. |

### tickets/execution/

| Package | Purpose |
|---|---|
| `tickets/execution/process` | Build the runtime environment, bootstrap a container, run POSIX shell steps. |
| `tickets/execution/apply` | Persist execution result + transition the ticket. |
| `tickets/execution/publish` | Comment back on the ticket with the result. |
| `tickets/execution/tools` | Shared helpers for execution use cases. |

### tickets/codereview/

| Package | Purpose |
|---|---|
| `tickets/codereview/process` | Run code review steps against a PR. |
| `tickets/codereview/apply` | Persist review result + transition the ticket. |
| `tickets/codereview/publish` | Post review comments back to the PR. |

### tickets/decomposition/

| Package | Purpose |
|---|---|
| `tickets/decomposition/process` | Run decomposition steps to break a ticket into subtasks. |
| `tickets/decomposition/apply` | Persist decomposition result. |

## vcs/

| Package | Purpose |
|---|---|
| `vcs/installations/start` | Sign install state, return GitHub install URL. |
| `vcs/installations/complete` | Verify install state, persist the installation. |
| `vcs/installations/list` | List installations visible to the user. |
| `vcs/repositories/list_installation` | List repos in an installation. |
| `vcs/repositories/link` | Link a VCS repo to a Naoki project. Atomic with enqueueing the initial `NAOKIFILE_EVALUATION` job. |
| `vcs/repositories/list_links` | Read-side. |
| `vcs/oauth/start` | OAuth flow start (separate state secret from install). |
| `vcs/oauth/complete` | OAuth flow finish, persist `vcs_user_identities`. |

### vcs/agentworkspace/

The execution-side workspace lifecycle. Used during job runs that need a clone.

| Package | Purpose |
|---|---|
| `vcs/agentworkspace/prepare` | Mint installation token, embed in clone URL, clone via `GitWorkspace`. |
| `vcs/agentworkspace/commit` | Stage + commit. |
| `vcs/agentworkspace/push` | Push (token re-embedded). |
| `vcs/agentworkspace/cleanup` | Remove the workspace dir. |
| `vcs/agentworkspace/workspacepath` | Resolve and validate workspace directory paths. |

### vcs/webhooks/

| Package | Purpose |
|---|---|
| `vcs/webhooks/installation` | App install / suspend / delete events. |
| `vcs/webhooks/push` | Default-branch push → enqueue `NAOKIFILE_EVALUATION` (per head SHA via `IdempotencySuffix`). |
| `vcs/webhooks/pullrequest` | PR lifecycle. |
| `vcs/webhooks/prreview` | PR review submitted. |
| `vcs/webhooks/prreviewcomment` | PR review comment. |
| `vcs/webhooks/issuecomment` | Issue comment events. |

## workspace/

| Package | Purpose |
|---|---|
| `workspace/build_image` | Validate → fingerprint → exists (cache hit?) → build → verify → publish. Cache hit short-circuits before invoking the builder. |
| `workspace/smoke_image` | Run the project-level smoke phase against a built image. |
| `workspace/persist_virtual_draft` | Write a proposed NAOKIFILE draft to the database. |
| `workspace/evaluate_repo` | Resolve → parse → build for one repo. Strict precedence: an invalid committed blob fails without falling back to a draft. |
| `workspace/propose_naokifile` | Single LLM completion that drafts a NAOKIFILE for a repository. |
| `workspace/bootstrap` | Create and start a POSIX workspace container. |
| `workspace/posix_shell_steps` | Run NAOKIFILE-style RUN strings inside a bootstrapped container. |
| `workspace/helpers` | Shared constants and pure helpers for workspace use cases. |

## orchestrator/

| Package | Purpose |
|---|---|
| `orchestrator/enqueue` | Generic enqueue — wraps `JobQueue.Enqueue`, used by other use cases that need to queue inside a transaction. |
| `orchestrator/listbyticket` | Read-model for `GET /v1/jobs?ticket_id=…`. |

## Services

These live under `core/application/services/`. They coordinate across modules or contain reusable domain logic called by multiple consumers.

| Service | Purpose |
|---|---|
| `services/projects` | Runtime env resolution (vault + per-job overrides → env map) and declared-requirements aggregation (diff NAOKIFILE declarations against configured envs/secrets). |
| `services/tickets` | Ticket lifecycle state machine — transitions between BACKLOG/TODO/DOING/REVIEWING/DONE. Called by every ticket mutation. |
| `services/workspace` | NAOKIFILE blob resolution (repo blob > database draft precedence) and NAOKIFILE_EVALUATION job enqueue (idempotency-key + lock-key ownership). |

## Conventions

- **Domain naming, not channel naming.** Evaluation lives under `tickets/evaluation/`, not `orchestrator/evaluation/`. The fact that it runs as a queued job is an adapter detail.
- **Empty `Response{}` for void verbs.** Even delete and cleanup return `(*Response, error)` so the call shape is uniform across the codebase.
- **Local interfaces for orchestration.** Use cases that compose other use cases declare narrow interfaces *inside* their package and accept fakes in tests, instead of importing the concrete `*UseCase` type.
- **Sentinel errors at the use case.** When callers need to branch on outcome (e.g. `ErrNotFound`, `ErrInvalidDraft`), the sentinel is exported by the use case package itself and wrapped on return.
- **Cross-module coordination goes through services.** If use case A in module X needs data owned by module Y, it goes through Y's service, never directly to Y's use case.
