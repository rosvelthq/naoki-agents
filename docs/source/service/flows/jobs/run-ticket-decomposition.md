# Job DECOMPOSITION

Splits a parent ticket into child tickets via one LLM call, persists decomposition audit data, and enqueues a [TICKETS_EVALUATION](./run-ticket-evaluation.md) job per child. No container workspace and no publish step in v1. Enqueued from [TICKETS_EVALUATION](./run-ticket-evaluation.md) apply on the `DECOMPOSE` verdict, which can set the parent's `COMPLEX` agentic tag.

## Entry

`orc_jobs` row: `kind = 'DECOMPOSITION'`, `status = 'QUEUED'`. Claimed by the pool like other kinds (no `IsHandleable` gate).

**Who enqueues**

| Trigger | Source |
|---------|--------|
| TICKETS_EVALUATION apply (`DECOMPOSE` verdict) | `tickets/capabilities/ticketsevaluation/apply` → `JobDispatchService.Enqueue` (`decomposition.JobRequest` for the parent) |
| `scripts/service/jobsgen` | Backfill query for legacy evaluation records only |

**Payload** (`tickets/capabilities/decomposition/library/payload`):

```json
{"ticket_id":"<uuid>","evaluation_ref":"<tkt_events.id>"}
```

The worker decodes via the tree library — it does **not** import `decomposition/process` for payload.

Lock key: typically per-project serialization (set at enqueue time in apply).

## Pool lifecycle

Same contract as [run-ticket-evaluation.md](./run-ticket-evaluation.md#pool-claim--optional-gate--handle--terminal-write): `Claim` → `Handle` → `Complete` / `Fail` / `Snooze`. DECOMPOSITION does not implement `IsHandleable` and does not use the evaluation reaper.

- **process** LLM transport / infrastructure errors → crash-class → `Fail` (retry).
- **process** validation errors (bad JSON, invalid child count) → non–crash-class → `Complete(FAILED)`.
- **apply** any error → terminal `Failed` (no retry — duplicate children/enqueues risk).
- **depth exceeded** → `Complete(SUCCEEDED, "decomposition_depth_exceeded")` — audit records refusal; queue row is not Failed.

## Handle phases

Adapter: `adapters/workers/decomposition.Handler` — **process → apply** only.

### 1. Process — `tickets/capabilities/decomposition/process`

Scaffold: `process_decomposition_*.go` + `process/library/` (parser, prompts).

### 2. Apply — `tickets/capabilities/decomposition/apply`

Scaffold: `apply_decomposition_*.go`.

No publish use case (no tracker comment on split in v1).

## Bootstrap registration

`source/service/presentation/service/internal/bootstrap/wire/workers.go` registers the scoped decomposition worker in the same jobs and prerequisites block as `TICKETS_EVALUATION`:

- `composition/register_workers.go` wires the process and apply use cases.
- The pool uses `cfg.Jobs.Decomposition.Workers` for the worker count.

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
| Payload decode | `source/service/core/application/usecases/tickets/capabilities/decomposition/library/payload/` |
| Job log status | `source/service/core/application/usecases/tickets/capabilities/decomposition/library/joboutcome/` |
| Process / Apply | `source/service/core/application/usecases/tickets/capabilities/decomposition/{process,apply}/` |
| Evaluation apply (enqueue parent) | `source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/apply/` |
| Pool / queue | `source/service/adapters/workers/pool.go`, `services/jobmachine/postgres/` |
| Bootstrap | `source/service/presentation/service/internal/bootstrap/wire/workers.go` |
