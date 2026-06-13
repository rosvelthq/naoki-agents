# Job CODE_REVIEW

LLM-backed review of an opened PR, persists verdict on the ticket, optionally auto-merges via VCS, and publishes tracker-facing updates. One job per PR enqueued from [TICKETS_EXECUTION](./run-ticket-execution.md) publish.

## Entry

`orc_jobs.kind = 'CODE_REVIEW'`. Claimed by dedicated pool goroutines (`NAOKI_CODE_REVIEW_WORKERS`, default 2).

**Who enqueues**

| Trigger | Source |
|---------|--------|
| TICKETS_EXECUTION publish | `tickets/capabilities/ticketsexecution/publish` (`enqueueCodeReviews`) |

**Payload** (`tickets/capabilities/codereview/library/payload`):

```json
{"installation_id":"...","repo_full_name":"owner/repo","pr_number":1,"ticket_id":"...","attempt_id":"..."}
```

Worker decodes from the tree library — not `tickets/capabilities/codereview/process`.

## Pool lifecycle

Adapter: `adapters/workers/codereview.Handler`.

| Outcome | Pool action |
|---------|-------------|
| Bad payload | `Complete(FAILED)` — no retry |
| Process error + crash-class | `Fail` — retry |
| Process error + tool-class | `Complete(FAILED)` |
| Apply error | `Complete(FAILED)` — no retry (duplicate enqueue risk) |
| Publish error | `Complete(SUCCEEDED, note)` — durable state already in apply |
| Success | `Complete(SUCCEEDED)` |

## Handle phases

**process → apply → publish**

### 1. Process — `tickets/capabilities/codereview/process`

Scaffold: `process_codereview_*` + `process/library/`.

### 2. Apply — `tickets/capabilities/codereview/apply`

Scaffold: `apply_codereview_*`.

### 3. Publish — `tickets/capabilities/codereview/publish`

Scaffold: `publish_codereview_*` + `publish/library/` (formatter).

## Bootstrap registration

`presentation/service/internal/bootstrap/wire/workers.go` — same block as EXECUTION, when `llm != nil && vcsReg != nil`:

- `crLoop := agentloophatsu.New(agentloophatsu.Config{Model: crModel}, logger)` (`crModel` from `cfg.Jobs.CodeReview.Model`, fallback `cfg.Jobs.Eval.Model`)
- `processcodereview.NewUseCase(vcsReg, tickets, ticketTracker, crLoop, broadcast, llm, webSearch, webFetch, ticketMove, Config{Threshold: cfg.Jobs.CodeReview.Threshold})`
- `applycodereview.NewUseCase(tickets, ticketTracker, tktEvents, jobQueue, broadcast, ticketMove)`
- `publishcodereview.NewUseCase(tickets, vcsReg, broadcast, cfg.Jobs.CodeReview.AutoMerge)`
- `pool.Register(WithTicketJobBroadcast(codereviewworker.New(...).WithLogger(logger), broadcast), cfg.Jobs.CodeReview.Workers)` (`NAOKI_CODE_REVIEW_WORKERS`, default 2)

## Effects

| Target | Change |
|--------|--------|
| `tickets` / `tkt_events` | code review audit |
| GitHub (or provider) | review comments, optional merge |

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/codereview/handler.go` |
| Payload decode | `source/service/core/application/usecases/tickets/capabilities/codereview/library/payload/` |
| Job log status | `source/service/core/application/usecases/tickets/capabilities/codereview/library/joboutcome/` |
| Process / Apply / Publish | `source/service/core/application/usecases/tickets/capabilities/codereview/{process,apply,publish}/` |
| Bootstrap | `presentation/service/internal/bootstrap/wire/workers.go` (~307–331) |
