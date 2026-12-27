# Job TICKETS_EXECUTION

Runs the agentic implementation loop for a single ticket in repo image(s), records an execution attempt on `tkt_events`, updates ticket state, opens PRs, and enqueues [CODE_REVIEW](./run-code-review.md) jobs from the publish phase. Enqueued from [TICKETS_EVALUATION](./run-ticket-evaluation.md) apply when the verdict is `EXECUTE` and the ticket passes the execution gate.

## Entry

`orc_jobs.kind = 'TICKETS_EXECUTION'`. Execution workers call `ClaimCapped` with per-org and instance-wide RUNNING caps (FCFS among eligible rows). See [job-queue.md](../../reference/job-queue.md#execution-concurrency-tickets_execution).

**Who enqueues**

| Trigger | Source |
|---------|--------|
| TICKETS_EVALUATION apply (`EXECUTE` verdict) | `tickets/capabilities/ticketsevaluation/apply` |
| `scripts/service/jobsgen` | Backfill |

**Payload** (`tickets/capabilities/ticketsexecution/library/payload`):

```json
{ "ticket_id": "<uuid>", "evaluation_ref": "<tkt_events.id optional>" }
```

Legacy jobs may still use the evaluation shape `{ "tickets": ["<uuid>"], "summary_ref": "..." }` — decoded by `tickets/capabilities/ticketsexecution/library/payload.DecodePayload`.

**IsHandleable:** blocks until every linked repo has a succeeded `wsp_image_builds` row (parity with evaluation). Project with no linked repos → `WorkerBlockCritical` (UNWORKABLE). Pending image → snooze **5 minutes**. Process may still return `StoppedReasonNoRepoImage` for race windows; handler maps that to `ErrBlocked` → same 5-minute snooze.

## Pool lifecycle

Standard pool (`pool.go`):

- **process** crash-class → `Fail` (retry).
- **No repo image** — `workers.ErrBlocked` or IsHandleable minor block → snooze **5 minutes**.
- **apply / publish** — terminal classification via `tickets/capabilities/ticketsexecution/library/joboutcome` (FAILED / UNWORKABLE / SUCCEEDED).

## Handle phases

Adapter: `adapters/workers/execution.Handler` — **process → apply → publish → record**.

### 1. Process — `tickets/capabilities/ticketsexecution/process`

Scaffold: `process_ticketsexecution_*.go` + `process/library/`. Orchestrates preflight → begin run → workspaces → agent loop → capture/push.

- Hatsu agent loop on `LLMAgent`; container work via `EnvironmentsProvider`.
- **Preview-class environment (1:1 with evaluation/preview):** reuses the ticket’s RUNNING `orc_environments` row when present; otherwise `ProvisionBooting` + sync `boot.UseCase` (same lock-safe path as evaluation). Sessions attach via `sessionworkspace`. Legacy parallel `group.Boot` remains only when lifecycle/boot deps are unset (unit tests).
- Evaluation summary loaded from `tkt_events` when `evaluation_ref` is set.
- Agent loop includes read-only **`naoki_*` tools** (same `library/ticketcontext/` gate as evaluation). On re-runs or tickets with history, the prompt directs the agent to call `naoki_get_ticket` and `naoki_list_activity` before editing code.
- **Dependency preflight** (after infra gates, before `openAttempt`): `dependencyanalyzer` scans project peers (`IN_PROGRESS` / `IN_REVIEW`) and open Naoki PR branches (`naoki/exec/{ticketId}/1`). Confidence **> 0.7** → `ApplyBlocker` + gate `StoppedReasonBlockedDependency` (no agent loop). **0.3–0.7** → append `DEPENDENCY_HINT` event only.
- **Post-publish dependency check** (after PR open, before CODE_REVIEW enqueue): analyzes paths from workspace diffs; auto-block **> 0.7** → `ApplyBlocker`, PR kept, no CODE_REVIEW.
- Prompt helpers: `process/library/`.

### 2. Apply — `tickets/capabilities/ticketsexecution/apply`

Scaffold: `apply_ticketsexecution_*.go` + `library/transitions.go`.

- Transitions ticket via **TicketMoveService** (required; nil `moveSvc` fails Execute): Succeeded → IN_REVIEW; GaveUp → BLOCKED; Failed/Aborted → TO_DO (including multi-hop from IN_REVIEW when a retry fails after code review).
- **Dependency preflight:** preflight gate → attempt `StatusFailed` + `StoppedReasonBlockedDependency`. If the ticket is already `BLOCKED` from `ApplyBlocker`, apply **does not** move it back to `TO_DO`. Job log: `UNWORKABLE` with gate note (`FinalMessage`), not "agent gave up". **Post-publish:** handler override `"PR published; ticket blocked by dependency: …"`.
- Does **not** append `tkt_events` or enqueue CODE_REVIEW.

**Record** — `apply.RecordExecutedEvent` (handler, after publish succeeds):

- Runs only when apply and publish both succeed (`pubErr == nil`).
- Appends `tkt_events` row (`Kind=EXECUTED`) with attempt metadata + PR refs (no diffs in payload).
- Replay with the same attempt ID reuses the existing row (no duplicate).

### 3. Publish — `tickets/capabilities/ticketsexecution/publish`

Scaffold: `publish_ticketsexecution_*.go` + `library/` (formatters, route indexes).

- **Behind gate (W3809):** remote-detect vs route `BaseBranch` before opening PRs; on `branch_behind` → fail + CTA to [run-git-sync-base](./run-git-sync-base.md) (`POST …/git-sync`); never boots from publish.
- Opens PRs per delta outcome (routes matched by `repository_id`).
- Runs **post-publish dependency check** on shipped diff paths; when auto-block applies, keeps PR, blocks ticket, skips CODE_REVIEW.
- Enqueues one `CODE_REVIEW` job per PR when post-publish is clear.
- Sets `agentic=queued` when review jobs are enqueued (**TicketMoveService** required only in that branch; nil `ticketMove` is OK for GaveUp/Failed comment-only publish).

## Investigation tickets

Same job kind (`TICKETS_EXECUTION`) — no separate queue kind. Set `tickets.purpose = INVESTIGATION` on the ticket. The agent prompt forbids commits/deltas; `tickets/capabilities/ticketsexecution/library/joboutcome` allows SUCCEEDED without PR/diff. Workspaces still require linked repos and succeeded image builds (same as implementation tickets).

## Bootstrap registration

`presentation/service/internal/bootstrap/wire/workers.go` (when LLMAgent + jobs enabled):

- `processexecution.NewUseCase(...)` — includes `TicketEvent` and `Project` repos for evaluation summary and `naoki_list_tickets` org scope
- `applyexecution`, `publishexecution`
- `executionworker.New(..., Ticket, TicketTracker, VCSRepoLink, RepoImageBuild)`

## Effects

| Target | Change |
|--------|--------|
| `tkt_events` | EXECUTED rows (attempt metadata + PR refs) |
| `tickets` / agentic | status moves + audit |
| VCS | branches, PRs |
| `orc_jobs` | CODE_REVIEW per PR |

**Note:** there is no `ticket_executions` table — attempt data lives in `tkt_events` payload (L-EXEC-02).

## Code index

| Area | Path |
|------|------|
| Handler | `adapters/workers/execution/handler.go` |
| Payload | `usecases/tickets/capabilities/ticketsexecution/library/payload/` |
| Process | `usecases/tickets/capabilities/ticketsexecution/process/` (`process_ticketsexecution_*.go` + `library/`) |
| Apply | `usecases/tickets/capabilities/ticketsexecution/apply/` (`apply_ticketsexecution_*.go` + `library/transitions.go`) |
| Publish | `usecases/tickets/capabilities/ticketsexecution/publish/` (`publish_ticketsexecution_*.go` + `library/`) |
| Job log matrix | `usecases/tickets/capabilities/ticketsexecution/library/joboutcome/` |
| Worker delegate | `adapters/workers/jobstatus.go` (`FromExecutionAttempt`) |
| Wire | `presentation/service/internal/bootstrap/wire/workers.go` |
