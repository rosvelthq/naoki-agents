# Use-case reference

Every package under `core/application/usecases/` listed by domain. Each use case is a struct with a `NewUseCase(...)` constructor and a single `Execute(ctx, cmd) (Response, error)` method, in its own package with `{prefix}_command.go`, `{prefix}_response.go`, `{prefix}_usecase.go`, `{prefix}_execute.go`, `{prefix}_test.go` (see [RUC-02](../rules/usecases/ruc-02-package-scaffold.md) and [RUC-03](../rules/usecases/ruc-03-code-shape.md)).

For layering rules, read [architecture/README.md](../architecture/README.md). This page is the package index.

## identity/

Layout: `identity/capabilities/` only (no `resources/`).

| Package | Purpose |
|---|---|
| `identity/capabilities/authentication/signin` | Validate credentials, return session via `AuthProvider` + auth provision. HTTP route optional (`INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED`). |
| `identity/capabilities/authentication/signup` | Supabase signup + session; provisions Naoki account on first auth. HTTP route optional (`INTERNAL__AUTH__SIGNUP_ENABLED`). |
| `identity/capabilities/otp/send` | Issue an OTP via `AuthProvider`. |
| `identity/capabilities/otp/verify` | Verify OTP, return session (via auth provision when needed). |

## organizations/

Layout: `organizations/resources/` + `organizations/capabilities/invites/accept`.

| Package | Purpose |
|---|---|
| `organizations/resources/organizations/create` | Create org. |
| `organizations/resources/organizations/get` | Fetch current org. |
| `organizations/resources/organizations/list` | List orgs for account. |
| `organizations/resources/organizations/update` | Patch org fields. |
| `organizations/resources/organizations/delete` | Delete org. |
| `organizations/resources/members/list` | List members. |
| `organizations/resources/members/update` | Update member role/status. |
| `organizations/resources/members/remove` | Remove member. |
| `organizations/resources/invites/create` | Invite member (enqueue email job). |
| `organizations/capabilities/invites/accept` | Accept invitation. |
| `organizations/resources/invites/cancel` | Cancel pending invite. |
| `organizations/resources/invites/list` | List pending invites. |
| `organizations/resources/invites/preview` | Preview invite token. |
| `organizations/resources/roles/list` | Org role catalog. |

## projects/

Layout: `projects/resources/` (CRUD + sub-entities) + `projects/capabilities/` (backlog).

### projects/resources/projects/

| Package | Purpose |
|---|---|
| `projects/resources/projects/create` | Create a project under an org. |
| `projects/resources/projects/list` | List projects visible to the account. |
| `projects/resources/projects/get` | Fetch one project. |
| `projects/resources/projects/delete` | Delete a project (cascades through repository). |

### projects/resources/{members,variables,roles,mcpservers}/

| Package | Purpose |
|---|---|
| `projects/resources/members/{add,list,update,remove}` | Project membership. |
| `projects/resources/variables/{delete,list,upsert}` | Per-linked-repository variables (`wsp_variables`; plaintext or sensitive/pgcrypto). |
| `projects/resources/mcpservers/{delete,list,upsert,link,unlink}` | Org MCP catalog + project links. |
| `projects/resources/roles/list` | Project role catalog. |

### projects/capabilities/backlog/

| Package | Purpose |
|---|---|
| `projects/capabilities/backlog/generate` | LLM draft backlog from name + description. |
| `projects/capabilities/backlog/create` | Materialize project + tickets from generated backlog. |

### Other

| Package | Purpose |
|---|---|
| `projects/projecterrs` | Shared sentinel errors for the projects module. |

## tickets/

Layout: `tickets/resources/` (CRUD + sub-entities) + `tickets/capabilities/` (job pipelines).

### tickets/resources/tickets/

| Package | Purpose |
|---|---|
| `tickets/resources/tickets/create` | Create a ticket inside a tracker. |
| `tickets/resources/tickets/get` | Fetch one ticket. |
| `tickets/resources/tickets/list` | List tickets in a tracker. |
| `tickets/resources/tickets/update` | Patch ticket fields. |
| `tickets/resources/tickets/delete` | Delete a ticket. |

### tickets/resources/labels/

| Package | Purpose |
|---|---|
| `tickets/resources/labels/add` | Add a label. |
| `tickets/resources/labels/list` | List labels on a ticket. |
| `tickets/resources/labels/remove` | Remove a label. |

### tickets/resources/relations/

| Package | Purpose |
|---|---|
| `tickets/resources/relations/add` | Add parent / blocker / dependent edge. |
| `tickets/resources/relations/list` | List relations on a ticket. |
| `tickets/resources/relations/remove` | Remove a relation. |

### tickets/resources/threads/

| Package | Purpose |
|---|---|
| `tickets/resources/threads/create` | Create a conversation thread on a ticket. |
| `tickets/resources/threads/list` | List threads on a ticket. |

### tickets/resources/messages/

| Package | Purpose |
|---|---|
| `tickets/resources/messages/create` | Post a message in a thread. |
| `tickets/resources/messages/list` | List messages in a thread. |

### tickets/resources/trackers/

| Package | Purpose |
|---|---|
| `tickets/resources/trackers/list` | List trackers in a project. |
| `tickets/resources/trackers/get` | Fetch one tracker. |
| `tickets/resources/trackers/delete` | Delete a tracker. |

### tickets/resources/events/

| Package | Purpose |
|---|---|
| `tickets/resources/events/list` | List ticket audit events (`tkt_events`). Golden ref for ticket **resources** RUC-01 + RUC-02. |

### tickets/capabilities/ticketsevaluation/

The `evaluation` worker (`TICKETS_EVALUATION`) runs process and apply. Inspect the evaluation event and job log for the result.

| Package | Purpose |
|---|---|
| `tickets/capabilities/ticketsevaluation/process` | Build prompt, call `LLMClient`, return verdict, effort, and confidence. |
| `tickets/capabilities/ticketsevaluation/apply` | Update ticket effort and confidence and append an `EVALUATED` event to `tkt_events`. Can enqueue `TICKETS_EXECUTION` or `DECOMPOSITION`. Apply errors are terminal. |

### tickets/capabilities/ticketsexecution/

Three-step pipeline orchestrated by the `execution` worker (`TICKETS_EXECUTION`).

| Package | Purpose |
|---|---|
| `tickets/capabilities/ticketsexecution/process` | Build the runtime environment, bootstrap a container, run POSIX shell steps. |
| `tickets/capabilities/ticketsexecution/apply` | Persist execution result + transition the ticket. |
| `tickets/capabilities/ticketsexecution/publish` | Comment back on the ticket with the result; open PRs. Fails with `branch_behind` + CTA when head is behind base (no boot). |

Agent-loop tool catalog: `core/application/library/tools` (not under this module tree). Includes `git_ensure` (W3809).

### tickets/capabilities/gitsync/

| Package | Purpose |
|---------|---------|
| `tickets/capabilities/gitsync/process` | `GIT_SYNC_BASE`: boot → merge → close. |
| `tickets/capabilities/gitsync/enqueue` | Queue `GIT_SYNC_BASE` via `POST /v1/tickets/{id}/git-sync`. |

### tickets/capabilities/decomposition/

Two-step pipeline orchestrated by the `decomposition` worker (`DECOMPOSITION`).

| Package | Purpose |
|---|---|
| `tickets/capabilities/decomposition/process` | Run decomposition steps to break a ticket into subtasks. |
| `tickets/capabilities/decomposition/apply` | Persist decomposition result and create child tickets. |

### tickets/capabilities/codereview/

Three-step pipeline orchestrated by the `codereview` worker (`CODE_REVIEW`).

| Package | Purpose |
|---|---|
| `tickets/capabilities/codereview/process` | Run code review steps against a PR. |
| `tickets/capabilities/codereview/apply` | Persist review result + transition the ticket. |
| `tickets/capabilities/codereview/publish` | Post review comments back to the PR. |

## vcs/

Layout: `vcs/resources/` + `vcs/capabilities/{installations,oauth,repositoryinitialization,webhooks}`.

| Package | Purpose |
|---|---|
| `vcs/capabilities/installations/start` | Sign install state, return GitHub install URL. |
| `vcs/capabilities/installations/complete` | Verify install state, persist the installation. |
| `vcs/capabilities/oauth/start` | OAuth flow start (separate state secret from install). |
| `vcs/capabilities/oauth/complete` | OAuth flow finish, persist `vcs_identities`. |
| `vcs/capabilities/repositoryinitialization/process` | `REPOSITORY_INITIALIZATION` worker. |
| `vcs/resources/installations/list` | List installations visible to the user. |
| `vcs/resources/repositories/listforinstallation` | List repos in an installation. |
| `vcs/resources/repositories/initialize` | Validate inputs and enqueue `REPOSITORY_INITIALIZATION`. |
| `vcs/resources/links/create` | Link a VCS repo to a Naoki project. |
| `vcs/resources/links/{list,delete}` | List and remove links. |
| `vcs/resources/links/{listbranches,updatebranch}` | List branches and change the branch of a link. |
| `vcs/resources/links/evaluate` | Re-run the NAOKIFILE evaluation of a linked repository. |
| `vcs/resources/setups/{list,retry}` | Repositories being created from templates: list them, or queue a failed one again. |

### vcs/capabilities/webhooks/

| Package | Purpose |
|---|---|
| `vcs/capabilities/webhooks/installation` | GitHub `installation` events. |
| `vcs/capabilities/webhooks/push` | Default-branch push → enqueue `NAOKIFILE_EVALUATION` (per head SHA via `IdempotencySuffix`). |
| `vcs/capabilities/webhooks/mergerequest` | GitHub `pull_request` events (logging only). |
| `vcs/capabilities/webhooks/mergereview` | Pull request review events. |
| `vcs/capabilities/webhooks/mergecomment` | Pull request comment events. |

## workspace/

| Package | Purpose |
|---|---|
| `workspace/capabilities/images/build` | Validate → fingerprint → exists (cache hit?) → build → verify → publish. Cache hit short-circuits before invoking the builder. |
| `workspace/capabilities/images/smoke` | Run the project-level smoke phase against a built image. |
| `workspace/capabilities/naokifile/run` | Multi-turn agent loop that writes and validates a NAOKIFILE. |
| `workspace/capabilities/naokifile/commit` | Build step of that loop: persist draft → evaluate → record and smoke. |
| `workspace/capabilities/naokifile/propose` | Draft a NAOKIFILE for a repository. |
| `workspace/capabilities/naokifile/lint` | Check NAOKIFILE documents for parse and schema errors. |
| `workspace/capabilities/nscript/lint` | The same check for standalone NSCRIPT documents. |
| `workspace/capabilities/yaml/format` | Render NAOKIFILE and NSCRIPT documents in canonical YAML. |
| `workspace/capabilities/environments/plan` | Resolve a group of NAOKIFILEs into the wiring of their environments. |
| `workspace/capabilities/repository/evaluate` | Resolve → parse → build for one repo. Strict precedence: an invalid committed blob fails without falling back to a draft. |
| `workspace/capabilities/repository/finalize` | Record a succeeded build and optionally run smoke. |
| `workspace/capabilities/runtime/bootstrap` | Boot a POSIX workspace environment. |
| `workspace/capabilities/runtime/shellsteps` | Run sequential POSIX shell steps inside it. |
| `workspace/resources/drafts/persist` | Write a proposed NAOKIFILE draft to the database. |

## chat/

`chat/resources/conversations/{create,get,list,update,archive}`, `chat/resources/messages/{get,list}` and `chat/capabilities/messages/send`.

## slack/

`slack/oauth/{start,complete}`, `slack/status` and `slack/disconnect`.

## orchestrator/

`orchestrator/resources/environments/{create,get,list,destroy}`, `orchestrator/capabilities/environments/{boot,reboot,teardown}` and `orchestrator/capabilities/llmusage/recalculate`.

## billing/

Layout: `billing/resources/` + `billing/capabilities/{checkout,portal,webhooks,seatsync}`.

| Package | Purpose |
|---|---|
| `billing/resources/plans/list` | Public catalog of active packages. Auth-only HTTP. |
| `billing/resources/entitlements/get` | Package + override snapshot for the current org. |
| `billing/resources/subscriptions/get` | Local subscription row for the current org (owner). |
| `billing/capabilities/checkout/start` | Create a Stripe Checkout Session for a paid package. |
| `billing/capabilities/portal/start` | Create a Stripe Customer Portal session. |
| `billing/capabilities/webhooks/checkout` | Idempotent `checkout.session.completed`. |
| `billing/capabilities/webhooks/subscription` | Idempotent `customer.subscription.{created,updated,deleted}`. |
| `billing/capabilities/seatsync/apply` | `BILLING_SEAT_SYNC` worker: push active-member quantity to Stripe. |

## outbound/

| Package | Purpose |
|---|---|
| `outbound/check` | OUTBOUND_CHECK worker: notifier dispatch. |
| `outbound/sendemail` | `SEND_EMAIL` worker: SMTP delivery from job payload. |

## Services

| Service | Purpose |
|---|---|
| `services/authprovision` | First-login Naoki account + Personal org provisioning after Supabase session (`FinalizeSession`). Used by signin, signup, verify OTP. |
| `services/projects` | Runtime inject map (`wsp_variables` + overlays → env map) and declared-requirements aggregation (diff NAOKIFILE `WORKFLOWS.ENVIRONMENT.VARIABLES` against configured repo variables). |
| `services/ticketmove` | Org-scoped ticket moves (status, substatus, agentic, cascades, evaluation enqueue, outbound check, broadcast). `EvalEnqueuer` gates workable evaluation jobs. |
| `services/workspace` | NAOKIFILE blob resolution (repo blob > database draft precedence). |
| `services/jobdispatch` | `JobDispatchService.Enqueue` — persists `library/jobenqueue/<kind>/JobRequest` rows via `output.JobQueue`. |
| `services/billing/entitlements` | Package + override snapshot and COUNT checks. |
| `services/billing/subscriptions` | Local Free ensure, Checkout/provider sync, seat-sync enqueue. |

## Conventions

- **Domain naming, not channel naming.** Evaluation lives under `tickets/capabilities/ticketsevaluation/`, not `orchestrator/enqueue/`. The fact that it runs as a queued job is an adapter detail.
- **Empty `Response{}` for void verbs.** Even delete and cleanup return `(*Response, error)` so the call shape is uniform across the codebase.
- **Local interfaces for orchestration.** Use cases that compose other use cases declare narrow interfaces *inside* their package and accept fakes in tests, instead of importing the concrete `*UseCase` type.
- **Sentinel errors at the use case.** When callers need to branch on outcome (e.g. `ErrNotFound`, `ErrInvalidDraft`), the sentinel is exported by the use case package itself and wrapped on return.
- **Cross-module coordination goes through services.** If use case A in module X needs data owned by module Y, it goes through Y's service, never directly to Y's use case.
