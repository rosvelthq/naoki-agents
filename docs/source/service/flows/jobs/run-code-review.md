# Job CODE_REVIEW

LLM-backed review of an opened PR, persists verdict on the ticket, optionally auto-merges via VCS, and publishes tracker-facing updates. One job per PR enqueued from [TICKETS_EXECUTION](./run-ticket-execution.md) publish.

## Entry

`orc_jobs.kind = 'CODE_REVIEW'`. Claimed by dedicated pool goroutines (`NAOKI_CODE_REVIEW_WORKERS`, default 2).

**Who enqueues**

| Trigger | Source |
|---------|--------|
| TICKETS_EXECUTION publish | `execution/publish.enqueueCodeReviews` — payload includes `installation_id`, `repo_full_name`, `pr_number`, `ticket_id`, `attempt_id` |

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

### 1. Process — `tickets/codereview/process.UseCase.Execute`

- `VCSProviderRegistry` fetches PR diff/context.
- Single-turn `LLMClient` (`NAOKI_CODE_REVIEW_MODEL` or eval model fallback), threshold `NAOKI_CODE_REVIEW_THRESHOLD`.
- Returns structured review result (score, recommendation).

### 2. Apply — `tickets/codereview/apply.UseCase.Execute`

- Writes review outcome to ticket / events.
- May enqueue follow-up jobs via `JobQueue` when verdict requires it.

### 3. Publish — `tickets/codereview/publish.UseCase.Execute`

- VCS comment or merge when `NAOKI_CODE_REVIEW_AUTO_MERGE` enabled.
- Failures are non-fatal to queue status (see handler).

## Bootstrap registration

Registered in the same block as EXECUTION, when `llm != nil && vcsRegistry != nil`:

- `processcodereview.NewUseCase(vcsRegistry, tickets, llm, Config{Model, Threshold})`
- `applycodereview.NewUseCase(tickets, tktEvents, jobQueue)`
- `publishcodereview.NewUseCase(tickets, vcsRegistry, cfg.CodeReviewAutoMerge)`
- `pool.Register(codereviewworker.New(...), cfg.CodeReviewWorkers)`

## Effects

| Target | Change |
|--------|--------|
| `tickets` / `tkt_events` | code review audit |
| GitHub (or provider) | review comments, optional merge |

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/codereview/handler.go` |
| Process / Apply / Publish | `source/service/core/application/usecases/tickets/codereview/{process,apply,publish}/` |
| Payload | `codereview/process/payload.go` |
| Bootstrap | `bootstrap.go` (~1126–1146) |
