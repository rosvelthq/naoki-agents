# Job DECOMPOSITION

Splits a COMPLEX parent ticket into child tickets via one LLM call, persists decomposition audit data, and enqueues a [TICKETS_EVALUATION](./run-ticket-evaluation.md) job per child. No container workspace and no publish step in v1. Enqueued from [TICKETS_EVALUATION](./run-ticket-evaluation.md) apply (COMPLEX verdict).

## Entry

`orc_jobs` row: `kind = 'DECOMPOSITION'`, `status = 'QUEUED'`. Claimed by the pool like other kinds (no `IsHandleable` gate).

**Who enqueues**

| Trigger | Source |
|---------|--------|
| TICKETS_EVALUATION apply (COMPLEX verdict) | `tickets/evaluation/apply.applyOne` → `JobQueue.Enqueue` |
| `scripts/service/jobsgen` | Tickets with COMPLEX evaluation and no in-flight decomposition |

**Payload** (`processdecomposition.DecodePayload`): `ticket_id`, `evaluation_ref` (links to parent evaluation event).

Lock key: typically per-project serialization (set at enqueue time in apply).

## Pool lifecycle

Same contract as [run-ticket-evaluation.md](./run-ticket-evaluation.md#pool-claim--optional-gate--handle--terminal-write): `Claim` → `Handle` → `Complete` / `Fail` / `Snooze`. DECOMPOSITION does not implement `IsHandleable` and does not use the evaluation reaper.

- **process** LLM transport / infrastructure errors → crash-class → `Fail` (retry).
- **process** validation errors (bad JSON, invalid child count) → non–crash-class → `Complete(FAILED)`.
- **apply** any error → terminal `Failed` (no retry — duplicate children/enqueues risk).
- **depth exceeded** → `Complete(SUCCEEDED, "decomposition_depth_exceeded")` — audit records refusal; queue row is not Failed.

## Handle phases

Adapter: `adapters/workers/decomposition.Handler` — **process → apply** only.

### 1. Process — `tickets/decomposition/process.UseCase.Execute`

- Loads parent ticket and evaluation context.
- Single LLM call (`NAOKI_DECOMPOSITION_MODEL`, falls back to `NAOKI_EVAL_MODEL`) produces structured child specs.
- Returns `Result` with `ParentID`, `Children`, optional depth-exceeded marker.

### 2. Apply — `tickets/decomposition/apply.UseCase.Execute`

- Enforces `MaxDecompositionDepth` (2); may return `DepthExceeded` without creating children.
- Transactional writes: child `tickets` rows, parent/child relations, `ticket_decompositions` attempt, `tkt_events` (`KindDecomposed`).
- For each child: enqueues `TICKETS_EVALUATION` with minimal payload (`tickets: [childId]`).
- Uses `TicketRepository` transactional helpers, `VCSRepositoryLinkRepository`, `TicketEventRepository`, `JobQueue`.

No publish use case (no tracker comment on split in v1).

## Bootstrap registration

`bootstrap.go` inside the same `JobsEnabled` + evaluation prereqs block as TICKETS_EVALUATION:

- `processdecomposition.NewUseCase(llm, tickets, Config{Model: decompModel})`
- `applydecomposition.NewUseCase(tickets, trackers, repoLinks, tktEvents, jobQueue, ...)`
- `pool.Register(decompositionworker.New(decompProcUC, decompApplyUC), cfg.DecompositionWorkers)` (`NAOKI_DECOMPOSITION_WORKERS`, default 1).

Disabled when evaluation worker is disabled (shared gate).

## Effects

| Target | Change |
|--------|--------|
| `tickets` | new child rows; parent may stay BLOCKED |
| `tkt_events` | DECOMPOSED payloads |
| `orc_jobs` | N × TICKETS_EVALUATION for children |

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/decomposition/handler.go` |
| Process / Apply | `source/service/core/application/usecases/tickets/decomposition/{process,apply}/` |
| Evaluation apply (enqueue) | `source/service/core/application/usecases/tickets/evaluation/apply/use_case.go` |
| Pool / queue | `source/service/adapters/workers/pool.go`, `adapters/jobqueue/postgresql/` |
| Bootstrap | `bootstrap.go` (~1039–1060) |
