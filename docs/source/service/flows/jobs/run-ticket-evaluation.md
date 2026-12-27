# Job TICKETS_EVALUATION

Scores one or more tickets in an isolated container, saves effort and confidence, and appends an `EVALUATED` event to `tkt_events`. The apply phase enqueues [DECOMPOSITION](./run-ticket-decomposition.md) for `DECOMPOSE` or [TICKETS_EXECUTION](./run-ticket-execution.md) for `EXECUTE` if the ticket passes the execution gate. Requires a succeeded [NAOKIFILE_EVALUATION](./run-naokifile-evaluation.md) build per linked repo; enqueued from [transition-ticket-status.md](../tickets/transition-ticket-status.md). Realtime progress uses broadcast envelopes during process/apply; the agent-loop transcript is persisted on the ticket SYSTEM thread (parent message + replies, sealed at end).

## Entry

A row in `orc_jobs` with `kind = 'TICKETS_EVALUATION'` and `status = 'QUEUED'`. The worker pool claims it — there is no HTTP handler for this kind.

**Who enqueues**

| Trigger | Use case | Idempotency / lock |
|---------|----------|-------------------|
| Ticket transition to workable state | `ticketmove.EvalEnqueuer.EnqueueIfWorkable` (wired into `TicketMoveService`) | `ticket:{ticketId}:tickets_evaluation`, `lock_key = project:{projectId}`, `claimable_at = now + 30s` |
| DECOMPOSITION apply (per child) | `tickets/capabilities/decomposition/apply` | Per-child evaluation jobs |
| `scripts/service/jobsgen` | Backfill for tickets needing evaluation | Same key shape as transition |

The [HTTP transition](../tickets/transition-ticket-status.md) enqueues evaluation inside the transition transaction when `evalEnqueuer` is wired. Evaluation requires `INTERNAL__JOBS__ENABLED=true`, `INTERNAL__JOBS__AGENTIC__ENABLED=true`, and a job queue.

**Payload** (`tickets/capabilities/ticketsevaluation/library/payload`):

```json
{"tickets":["<uuid>", ...], "summary_ref": "<tkt_events.id optional>"}
```

The worker resolves tracker, project, VCS links, and installations at runtime. `DecodePayload` lives in the tree library — the handler does **not** import `evaluation/process`.

## Pool: claim → optional gate → Handle → terminal write

`adapters/workers/pool.go` runs one goroutine group per registered kind (`Register(handler, size)`).

1. **Claim** — `postgresql.Repository.Claim(workerID, []job.Kind{TICKETS_EVALUATION})` promotes the oldest eligible `QUEUED` row to `RUNNING`, inserts `orc_job_logs` with `locked_by` / `locked_key`, respects `claimable_at`, `expires_at`, and lock-key exclusion (no second `RUNNING` log with the same `lock_key`).
2. **IsHandleable** (evaluation handler only) — Before `Handle`, checks every repo linked to the ticket's project has a **succeeded** `wsp_image_builds` row (NAOKIFILE pipeline complete). Missing build → `Snooze` 30s (`BlockMinor`). Bad payload / missing ticket → `UNWORKABLE`. DB errors → job marked `Failed`.
3. **Handle** — see phases below.
4. **Terminal write**
   - `Handle` returns `(HandlerResult, nil)` → `queue.Complete(jobID, result.Status, result.Note, nil)` → `orc_jobs.status = FINISHED`.
   - `Handle` returns error + `interfaces.IsWorkerCrashClass` (runtime unavailable, resource exhausted, infrastructure) → `queue.Fail` → back to `QUEUED`, `attempt++`, `claimable_at` +5m; exhausted `max_attempts` → `FINISHED`.
   - Non–crash-class error from process → `Complete(FAILED, err)`.
   - Apply errors → `tickets/capabilities/ticketsevaluation/library/joboutcome` via `workers.FromEvaluationErrors` (FAILED or UNWORKABLE; not retried).

Worker ID format: `{WorkerID}-TICKETS_EVALUATION-{n}` (default base `naoki-worker`).

## Handle phases

Driving adapter: `adapters/workers/evaluation.Handler` — **process → apply**. Process opens a SYSTEM-thread parent (`… at base`), persists loop appends as replies, and seals the parent when the run finishes. The legacy flat `ticketsevaluation/publish` package remains available but is not the transcript path.

```mermaid
flowchart LR
  claim[Claim] --> gate{IsHandleable}
  gate -->|snooze| snooze[Snooze]
  gate -->|ok| proc[process.Execute]
  proc --> apply[apply.Execute]
  apply --> done[HandlerResult]
```

### 1. Process — `tickets/capabilities/ticketsevaluation/process`

Scaffold: `process_ticketsevaluation_*.go` + `process/library/` (topology, parser, ticket evaluation types).

- Loads tickets, tracker, project links, latest succeeded image per repo.
- **Dependency workflow (agent-owned):** after the evaluating move, the agent loop iterates between reading peer/repo state (`naoki_get_ticket`, `naoki_list_tickets`, …), inferring logical order, and declaring relations via **`naoki_create_relation`** (`BLOCKED_BY` / `CHILD_OF`). The tool validates org scope, same project, cycles, and applies `ApplyBlocker` for `BLOCKED_BY`. No pre-loop `WireOnStart` heuristics.
- **Preview-class environment (1:1 with `POST /v1/environments`):** `ProvisionBooting` inserts a BOOTING `orc_environments` row **without** enqueueing `ENVIRONMENT_BOOT` (avoids lock-key deadlock with the evaluation job’s `project:{id}` lock), then runs `boot.UseCase.Execute` inline — same naokifile image, ports, SETUP/RUN, and health as preview. Inventory runs via `sessionworkspace` attach. The environment stays **RUNNING** with idle TTL **5m** for `TICKETS_EXECUTION` reuse (no ephemeral disconnect).
- Agent loop includes **`naoki_*` tools** (read + `naoki_create_relation` on eval only) backed by `library/ticketcontext/` — org hard scope from the primary ticket's tracker; default list scope is the job project and excludes DONE/DELIVERED/CANCELLED unless filtered explicitly.
- Returns `processevaluation.Response` with each ticket's effort, confidence, verdict, and summary. The pool classifies errors returned by the process phase.

### 2. Apply — `tickets/capabilities/ticketsevaluation/apply`

Scaffold: `apply_ticketsevaluation_*.go`.

- Per ticket: updates `effort` and `confidence` on `tkt_tickets`, then appends an `EVALUATED` row to `tkt_events`. `DECOMPOSE` can move the ticket to `BLOCKED` with the `COMPLEX` agentic tag.
- Enqueues follow-up via `JobDispatchService.Enqueue`: `DECOMPOSITION` for `DECOMPOSE`, or `TICKETS_EXECUTION` for `EXECUTE` if the ticket passes the execution gate. `AMBIGUOUS` and `UNWORKABLE` enqueue no follow-up.
- TICKETS_EXECUTION: `library/jobenqueue/ticketsexecution.JobRequest`; DECOMPOSITION: `library/jobenqueue/decomposition.JobRequest` (both carry `evaluation_ref`).

Handler maps apply errors to `HandlerResult`; process errors propagate as `error` for pool classification.

### SYSTEM transcript

`ticketloop.EnsureJobParent` + `SystemReplyEvents` + `SealJobParent` (shared with execution): create a new SYSTEM parent (`<!-- nkjob:{jobLogId}@{jobId} -->`), wire `OnConversationAppend` replies to that `parentID` (same encode path as agentic/session), then `UpdateMessageContent` on the same parent with the evaluation summary (or an incomplete note on failure). Each claim/attempt (job log) gets its own parent. Flat `tickets/capabilities/ticketsevaluation/publish/` remains in-tree for the formatter helpers used by seal.

## Bootstrap registration

`presentation/service/internal/bootstrap/wire/workers.go`:

- Gated on `cfg.Jobs.Enabled` and `missingJobPrereqs` (container runtime + VCS registry). If disabled, stderr warning; API still runs.
- Wires `processevaluation` + `applyevaluation` and registers the evaluation worker with `cfg.Jobs.Eval.Workers` (env `PRESENTATION__WORKERS__EVALUATION__WORKERS`). Process UC receives `TicketEvent`, `Project`, and `DependencyAnalyzer` for `naoki_create_relation` (via `ApplyBlocker`).
- `evalEnqueuer` (`ticketmove.NewEvalEnqueuer`) passed into `ticketmove.NewTicketMoveService` when jobs enabled.
- `main.go`: `go deps.WorkerPool.Run(workerCtx)` when pool non-nil.

Requires DeepSeek or mock LLM, PostgreSQL job queue, ticket/repos/trackers/image-build adapters.

## Effects

| Store / system | What changes |
|----------------|--------------|
| `tkt_tickets` | effort, confidence, and verdict-driven status and agentic tag |
| `tkt_events` | `EVALUATED` rows |
| `thr_messages` (SYSTEM) | parent job message + loop replies; parent sealed at end |
| `orc_jobs` | follow-up DECOMPOSITION / TICKETS_EXECUTION rows |
| `orc_environments` | preview-class BOOTING→RUNNING row; idle TTL 5m after eval |
| Container runtime | same boot path as preview (`naoki.phase=environment`); left RUNNING for exec |
| External | LLM API, VCS clone (via boot.UseCase) |

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/evaluation/handler.go` |
| Payload decode | `source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library/payload/` |
| Job log status | `source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library/joboutcome/` |
| Reaper (containers) | `source/service/adapters/workers/evaluation/reaper.go` |
| Pool | `source/service/adapters/workers/pool.go` |
| Claim / Complete / Fail | `source/services/jobmachine/postgres/{claim,complete,fail,snooze}.go` |
| Enqueue (transition) | `source/service/core/application/services/ticketmove/enqueue_eval.go` |
| Process / Apply | `source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/{process,apply}/` |
| Publish (unwired) | `source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/publish/` |
| Kind constant | `source/service/core/domain/job/kind.go` |
| Bootstrap wire | `source/service/presentation/service/internal/bootstrap/wire/workers.go` |
| Main | `source/service/presentation/service/main.go` |
