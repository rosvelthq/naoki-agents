# Job CODE_REVIEW

LLM-backed review of an opened PR, persists verdict on the card, optionally auto-merges via VCS, and publishes tracker-facing updates. One job per PR enqueued from [TICKETS_EXECUTION](./run-ticket-execution.md) publish.

**Product rules** (DONE gate, agentic, reject, merge failure, multi-repo): [continuous-delivery.md](../../domain/continuous-delivery.md).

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
| Process error + tool-class | `Complete(FAILED)` — ticket → `IN_REVIEW`/`REVIEW_FAILED` |
| Apply error | `Complete(FAILED)` — ticket → `IN_REVIEW`/`REVIEW_FAILED` |
| Publish error (VCS review comment) | `Complete(SUCCEEDED, note)` — durable state already in apply |
| Finalize error | `Complete(FAILED)` |
| Merge failed (AUTO_MERGE) | `Complete(SUCCEEDED, note)` — ticket → `IN_REVIEW`/`MERGE_FAILED` |
| Success + merge OK | `Complete(SUCCEEDED)` — ticket → `DONE`/`AUTOMATIC` |

## Handle phases

**process → apply → publish → finalize**

### 1. Process — `tickets/capabilities/codereview/process`

Sets ticket `IN_REVIEW`/`REVIEWING` when linked. Scaffold: `process_codereview_*` + `process/library/`.

### 2. Apply — `tickets/capabilities/codereview/apply`

Persists review event; moves ticket to `IN_REVIEW`/`APPROVED` or `REJECTED`. Does **not** move to `DONE` or re-enqueue execution on reject.

### 3. Publish — `tickets/capabilities/codereview/publish`

Posts GitHub PR review comment (always COMMENT state), SYSTEM-thread tracker comment, and optionally squash-merges when `WORKERS__CODE_REVIEW__AUTO_MERGE=true`.

### 4. Finalize — `tickets/capabilities/codereview/finalize`

After successful publish: when auto-merge attempted and succeeded → `DONE`/`AUTOMATIC`; when merge failed → `IN_REVIEW`/`MERGE_FAILED` + SYSTEM note with provider error.

## Bootstrap registration

`presentation/service/internal/bootstrap/wire/workers.go` — same block as EXECUTION, when `llm != nil && vcsReg != nil`:

- `crLoop := agentloophatsu.New(agentloophatsu.Config{Model: crModel}, logger)` (`crModel` from `cfg.Jobs.CodeReview.Model`, fallback `cfg.Jobs.Eval.Model`)
- `processcodereview.NewUseCase(...)`
- `applycodereview.NewUseCase(...)`
- `publishcodereview.NewUseCase(tickets, vcsReg, broadcast, cfg.Jobs.CodeReview.AutoMerge)`
- `finalizecodereview.NewUseCase(tickets, ticketTracker, ticketMove)`
- `pool.Register(WithTicketJobBroadcast(codereviewworker.New(proc, apply, publish, finalize, autoMerge).WithLogger(logger), broadcast), cfg.Jobs.CodeReview.Workers)`

Auto-merge flag: `WORKERS__CODE_REVIEW__AUTO_MERGE` (default `false`; legacy `NAOKI_CODE_REVIEW_AUTO_MERGE` deprecated). See [continuous-delivery.md](../../domain/continuous-delivery.md).

## Multi-repo aggregate

When execution opens several PRs, each gets its own CODE_REVIEW job (same `attempt_id`). Per-job apply records the PR verdict; **finalize** (or equivalent aggregate step) sets card agentic from the combined set:

- Any PR still awaiting verdict → `INDETERMINATED`
- All PRs approved → `APPROVED` → merge batch when auto-merge enabled
- Any PR rejected → `REJECTED` (reject wins; no merge of siblings)

Details: [continuous-delivery.md](../../domain/continuous-delivery.md#multiple-prs-multi-repo-execution).

## Effects

| Target | Change |
|--------|--------|
| `tickets` / `tkt_events` | code review audit + agentic terminal states |
| GitHub (or provider) | review comments, optional squash merge |
| Ticket SYSTEM thread | review summary + merge failure notes |
| Outbound email | `TemplateReviewRequested` on `REJECTED`, `MERGE_FAILED`, `REVIEW_FAILED` |

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/codereview/handler.go` |
| Payload decode | `source/service/core/application/usecases/tickets/capabilities/codereview/library/payload/` |
| Job log status | `source/service/core/application/usecases/tickets/capabilities/codereview/library/joboutcome/` |
| Process / Apply / Publish / Finalize | `source/service/core/application/usecases/tickets/capabilities/codereview/{process,apply,publish,finalize}/` |
| Bootstrap | `presentation/service/internal/bootstrap/wire/workers.go` |
