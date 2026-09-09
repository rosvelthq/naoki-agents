# Business rules and constraints

Rules that live in the code but are not obvious from reading a single file. Read alongside [domain README](./README.md) and [flows/](../flows/README.md).

## Organization isolation

- Every **project** belongs to exactly one **organization**.
- Every **ticket tracker** belongs to exactly one **project**.
- Every **ticket** belongs to exactly one **tracker**.
- Every **repository link** is scoped to `(organization_id, project_id)`.
- An **account** can belong to many organizations (`org_members` join table with a role).
- **Owner** manages the organization subscription, Checkout, and Billing Portal. Any member may read entitlements. The public package catalog requires Bearer auth only (no `X-Organization-Id`).

**Enforced by:**
- Foreign keys in Postgres.
- `orgMw` HTTP middleware: every org-scoped route requires a valid `X-Organization-Id` header and checks membership before the handler runs.

## Who can work a ticket

Naoki only picks up a ticket when **both** are true:

1. The ticket's `assigned_agent_id` equals the Naoki agent UUID (there is one row in `agents` with `type = 'naoki'`).
2. The ticket's project has at least one row in `vcs_repository_links`.

If either is false, the ticket is still a valid ticket — users can transition it, comment on it, label it — but no evaluation job is enqueued.

This is checked in `services/ticketmove.EvalEnqueuer`. If the ticket is not workable, it returns `Enqueued: false` and does **not** fail. The caller (`TicketMoveService`) treats that as normal.

## Ticket status machine

Allowed transitions (enforced in `core/domain/ticket/status.go`):

```
BACKLOG     → TODO, CANCELLED
TODO        → DOING, BLOCKED, CANCELLED
DOING       → REVIEWING, BLOCKED, CANCELLED, TODO
REVIEWING   → DOING, DONE, BLOCKED, CANCELLED
BLOCKED     → TODO
DONE        → (terminal)
CANCELLED   → TODO       (a cancelled ticket can be resurrected)
```

Any transition not in this list returns an error. Application code never bypasses `Status.CanTransitionTo` — persisted status changes go through `ticketmove.TicketMoveService.Move`, which applies `ticket.Ticket.ApplyMove` for each step.

## Cascade rules on status change

Triggered automatically inside `ticketmove` (`moveWithCascade` in `core/application/services/ticketmove/svc_cascade.go`) on every successful `TicketMoveService.Move`:

| Trigger | Cascade |
|---|---|
| Ticket becomes `DONE` | For each ticket that is `BLOCKED_BY` this one: if **all** of its blockers are now `DONE` **and** the blocked ticket's `agentic` is `DEPENDENCY` or `PROACTIVE`, auto-transition it to `TODO`. Human/manual blocks (`agentic` nil) and evaluation blocks (`AMBIGUOUS`, `COMPLEX`, etc.) **never** auto-unblock. Then walk up to the parent (`CHILD_OF`): if **all** children are `DONE`, transition the parent to `DONE` too, recursively. |
| Ticket becomes `BLOCKED` | Transitively propagate `BLOCKED` to every ticket that is `BLOCKED_BY` this one. |
| Ticket leaves `BLOCKED` | Only allowed if no active blockers remain. |

**Depth cap:** 10. If the parent chain or dependent chain exceeds 10 levels, the cascade stops and returns an error. This is a guard against cycles in malformed relations.

**Atomicity:** all cascade writes happen in the same database transaction as the triggering transition. A failed cascade rolls back the whole thing.

**Events:** each applied step records `TicketMoved` (and `TicketBlocked` / `TicketUnblocked` where applicable) for broadcast and downstream handling.

## Evaluation is append-only

`ticket_evaluations` rows are never updated or deleted. Each evaluation run writes a new row with:

- `source` — `evaluation` (from the AI pipeline) or `human` (manual override).
- `source_ref` — the job ID for AI runs.
- `verdict`, `complexity`, `confidence`, `summary`, `reasoning`.

"The current evaluation" is not a stored thing — it is the latest row by `created_at` for a given ticket. The columns on `tickets` (`confidence`, `complexity`) mirror the latest evaluation for fast reads; they are written by the `apply` use case.

## Job retries and crash classification

- `max_attempts` defaults to `3`. The enqueue use case may override it per-kind.
- The worker pool classifies errors into **crash** vs. **non-crash** via `shared/retry/classify.go`.
- Crash errors inside `process` re-enqueue the job with `attempt + 1` until `max_attempts` is exhausted, then the job lands in `FAILED`.
- Errors inside `apply` or `publish` are **not retried**: re-running them would either duplicate ticket writes (apply) or duplicate external comments (publish). The policy is encoded in `adapters/workers/evaluation/handler.go`.
- `publish` failures land the job in `SUCCEEDED` with a `note` of `"publish: <err>"`: the apply already succeeded, so the job's main work is done. Publish is its own idempotent operation.

## Idempotency and lock keys

Two different mechanisms, often confused:

- **Idempotency key** — prevents enqueuing a duplicate trigger. Unique across **non-terminal** jobs. Once the job reaches a terminal status, the key is released and the same trigger can be re-enqueued. Owned by the enqueuing use case (for evaluation: `"ticket:<id>:<attempt>"`).
- **Lock key** — prevents two jobs from **running** at the same time. Unique across **running** jobs when not null. Different queued jobs with the same lock key are fine; only one can be `RUNNING` at once. Used to serialize work per project (`"project:<id>"`) or per ticket (`"ticket:<id>"`).

Details of the SQL guarantees: [reference/job-queue.md](../reference/job-queue.md).

## Enqueue-on-transition contract

When a ticket transitions **into** `TODO`, the transition use case calls the enqueue use case **inside the same transaction**. This means:

- If the enqueue fails, the transition is rolled back. The ticket does not silently end up in `TODO` with no job.
- If the ticket is not workable by Naoki, the enqueue use case returns `{Enqueued: false}` without error. The transition still commits.
- The worker only ever sees committed jobs; there is no race where a worker claims a job whose parent transition later rolled back.

## Container isolation rules

- One container per evaluation attempt.
- Workspace mounted at `/workspace` **read-only**.
- No outbound network (except the configured bridge for the LLM call, which currently runs on the host, not in the container).
- Cleanup is unconditional: the handler always tears down the container and removes the workspace directory, whether the evaluation succeeded, failed, or was cancelled.
- A reaper goroutine sweeps containers and workspace dirs older than a threshold as a backstop.

Local runtime: Docker; production runtime: ECS.

## GitHub install and OAuth state

- The `state` parameter on both install and user-OAuth flows is HMAC-signed with a short TTL (`installstatesigner/hmac`).
- Install secret (`GITHUB_INSTALL_STATE_SECRET`) and OAuth secret (`GITHUB_OAUTH_STATE_SECRET`) are **separate**. Rotating one must not invalidate the other.
- Webhook secret (`GITHUB_WEBHOOK_SECRET`) is separate again — one per environment.

## Directive rules

- Per project; one row per `(project_id, kind, name)`. Uniqueness is enforced by the DB.
- Five kinds: `COMMAND`, `CONVENTION`, `RULE`, `WORKFLOW`, `GUIDE`. Each means something different to the AI prompt builder.
- The `apply_rules` JSONB column is present but currently unused. It is reserved for conditional application of directives (by ticket label, repository, etc.).

## Ticket dependency analyzer (IP-191)

Cross-ticket dependency detection in the **same project** (not per tracker).

**Evaluation (agent-owned):** the TICKETS_EVALUATION agent loop uses `naoki_*` read tools plus `naoki_create_relation` to declare `BLOCKED_BY` / `CHILD_OF`. The tool validates org scope, same project, cycles, and calls `ApplyBlocker` for `BLOCKED_BY` when the job ticket is the dependent. No pre-loop `WireOnStart` heuristics on eval. Eval jobs enqueue with a **30s** `claimable_at` debounce per project.

**Execution (mechanical guards):** preflight and post-publish heuristics remain on TICKETS_EXECUTION; manual move to `IN_PROGRESS` uses `BeforeMoveToInProgress`.

| Confidence (execution heuristics only) | Action |
|---|---|
| **> 0.7** | `ApplyBlocker`: `BLOCKED_BY` relation; dependent → `BLOCKED` with `agentic=DEPENDENCY` |
| **0.3 – 0.7** | Deprecated for autonomous flow — no user-facing hints |
| **< 0.3** | Log only |

**Hooks:** execution process preflight; manual move to `IN_PROGRESS`; execution publish post-publish check. ~~evaluation `WireOnStart`~~ removed.

**Evaluation apply:** when the ticket is already `BLOCKED` with `agentic=DEPENDENCY`, evaluation verdicts `AMBIGUOUS`/`COMPLEX`/`UNWORKABLE` do **not** overwrite the dependency block.

**Cascade:** when a blocker reaches `DONE`, dependents with `agentic=DEPENDENCY` auto-unblock to `TO_DO` and re-enqueue `TICKETS_EVALUATION` when workable.

**Blockers:** stored as `tkt_relations` `BLOCKED_BY` edges only — no arrays on the ticket aggregate.

## Continuous delivery (code review → merge)

After execution opens PRs, [CODE_REVIEW](../flows/jobs/run-code-review.md) must not mark a card **DONE** until code is on the target branch. Full product rules: **[continuous-delivery.md](./continuous-delivery.md)**.

Summary:

| Rule | Behavior |
|------|----------|
| **DONE** | Only when all PRs for the attempt are merged (and reviews were approved when auto-merge applies). False DONE can wrongly unblock `BLOCKED_BY` dependents. |
| **Approve** | `IN_REVIEW` + `APPROVED`; merge + DONE only when `WORKERS__CODE_REVIEW__AUTO_MERGE=true` and VCS merge succeeds. |
| **Reject** | `IN_REVIEW` + `REJECTED`; no automatic `TICKETS_EXECUTION` re-enqueue. |
| **Merge fail** | `IN_REVIEW` + `MERGE_FAILED` + outbound. |
| **Review job fail** | `IN_REVIEW` + `REVIEW_FAILED` + outbound. |

`IN_REVIEW` agentic values include `QUEUED`, `REVIEWING`, `INDETERMINATED`, `APPROVED`, `REJECTED`, `MERGE_FAILED`, `REVIEW_FAILED` (not `REVIEWED`).

## Agent ticket context tools (`naoki_*`, Phase 2A+)

Virtual tools in **TICKETS_EVALUATION** (read + `naoki_create_relation`) and **TICKETS_EXECUTION** (read-only) agent loops. All reads go through `library/ticketcontext/`.

| Scope | Rule |
|---|---|
| **Hard — organization** | `JobScope.OrganizationID` from the primary ticket's tracker. Cross-org ticket id → same response as missing (`naoki: ticket not found or not accessible`). |
| **Soft — project** | Default list scope = job project. `naoki_get_ticket` / threads / relations / activity allowed cross-project within the same org. `naoki_list_tickets(scope=organization)` capped (≤10 projects, limit ≤50). |

Tool parameters must not accept `organization_id`, `org_id`, or free `project_id` overrides. `JobScope` is built in bootstrap/worker wiring, never from LLM args.

## Assistant Chat

Assistant Chat is an organization-scoped, single-user conversation surface in Phase 1. Rows live in **`thr_threads`** with `type = ASSISTANT` and **no** `thr_ticket_threads` row (D-THR-02). Access is limited to the creator (`created_by = account_id`). Same-org non-creators receive the same not-found behavior as cross-org callers. `thr_thread_members` is populated on create (owner row) but Phase 1 ACL checks only `created_by`; the members table is reserved for future sharing.

HTTP surface: `/v1/assistant/threads` (preferred). Legacy `/v1/chat/conversations` remains as an alias. Replies (`parent_message_id`) are allowed on **DISCUSSION** (agentic) and **SYSTEM** (job transcript: parent summary + loop replies) — L-MSG-02. Not on ASSISTANT/CHAT. Human POST on `/v1/threads/{id}/messages` and human attachment upload on `/v1/threads/{id}/attachments` targeting **SYSTEM** are rejected (CHAT → sessions; SYSTEM → pipeline writers). Human message create remains **DISCUSSION only**.

## Billing packages and entitlements

- `bil_plans` is the physical catalog. Runtime never branches on `plan == "pro"`; behavior comes from the six package dimensions and org overrides.
- JSON `null` on a limit means unlimited. Integer `0` means zero. An absent override keeps the package value.
- One `bil_subscriptions` row per organization. Free is a local `ACTIVE` row with no Stripe `subscription_rid`.
- Only `ACTIVE` and `TRIALING` use the paid package. Any other status (including `CANCELED` after `customer.subscription.deleted`) resolves entitlements as Free. `deleted` also clears `subscription_rid`, keeps `customer_rid`, and leaves the org ready for a new Checkout and Portal by Customer. Downgrade never deletes existing resources. If any org-level count (seats, projects, repositories, tickets, mcp_servers) is already over its finite cap, the org is frozen: creates return 402 and work jobs plus interactive LLM sends are rejected until usage is at or below the cap or the org pays for a package that covers it. At cap (`current == limit`) work still runs. `threads_per_ticket` is per-ticket and is not part of the org freeze. Billing off stays unlimited.
- Checkout does not assign the paid package. Subscription webhooks (`created` / `updated` / `deleted`) are the only writers of plan, status, period, and `synced_at`. Seat sync may update `seats` after Stripe accepts the quantity change; it must not stamp `synced_at`. Events are claimed once and applied only when `synced_at` is null or older than the event.
- Quota checks use COUNT-then-create. Two concurrent creates may briefly exceed the limit (v1 limitation; no advisory locks).

**Enforced by:** `EntitlementsService.Check` in the creating use cases; `EntitlementsService.CheckWithinQuota` in `jobdispatch` (kinds with `RequiresQuota`) and session/agentic/chat send. HTTP 402 `plan_limit_reached` with `feature`, `limit`, `current`. Exempt job kinds: `SEND_EMAIL`, `BILLING_SEAT_SYNC`, `ENVIRONMENT_TEARDOWN`.

## Ticket thread cardinality (D-THR-10)

| Type | Per ticket |
|------|------------|
| `SYSTEM` | Exactly one (created with the ticket; not via HTTP create) |
| `DISCUSSION` | At least one; additional DISCUSSION threads allowed |
| `CHAT` | Zero or more (sessions create one) |
| `ASSISTANT` | Not ticket-attached |

Archived threads reject new sends with the same not-found response as a missing thread.

The chat host can call only the read-only `naoki_*` tools: get/list tickets, get/list threads, list relations, and list activity. Write tools such as `naoki_create_relation` are deliberately excluded. Adding write tools requires an RBAC permission, explicit allowlist change, and threat-model review.

Only one send can run per assistant thread at a time. The repository acquires a short send lease (`current_send_*` on `thr_threads`) before streaming starts, releases it in a defer, and treats an expired lease as claimable. A competing send returns conflict before SSE starts.

The assistant system prompt is versioned in code (`SystemPromptV1`) and prepended in memory for every send; it is not persisted as a chat message. Persisted rows contain only productive user, assistant, and tool-result messages (assistant path may still use transitional `chat_role` / `chat_content` columns alongside typed message fields).

Assistant and tool-result messages are persisted through the fallible `OnConversationAppend` callback when each turn completes. `text_delta` SSE frames stream incremental provider text during the turn; tool-call and `done` frames follow after the assistant turn is persisted. If persistence fails, the loop stops with `PERSISTENCE_ERROR`. If the client disconnects after streaming starts, lease release marks the last assistant message as `interrupted=true` so replay can show the partial run.

## Hard invariants checked at construction

These blow up with an error if violated when building a domain value. They exist because the domain refuses to hold a nonsensical state:

- `Ticket` requires non-empty `ticket_tracker_id`, `name`, `description`.
- `Status` transitions go through `CanTransitionTo`.
- `Confidence` is `0..100` inclusive or unset.
- `Complexity` is one of `SIMPLE`, `STANDARD`, `COMPLEX` or unset.
- `Job.max_attempts >= 1`, `attempt >= 0`.
- `Account` requires non-empty `email` and `supabase_id`.
- `TicketRelation` types are `CHILD_OF` or `BLOCKED_BY`; DB uniqueness on `(from_ticket_id, to_ticket_id, type)`.
- `Directive` uniqueness on `(project_id, kind, name)`.
- `VCSRepositoryLink` uniqueness on `(project_id, installation_id, repo_id)`.
