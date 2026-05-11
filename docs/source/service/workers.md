# Workers

The job-queue driving adapter. Lives in `adapters/workers/`.

A worker is *not* a use case — it is the bridge between "a job arrived in the queue" and "run this use case". Use cases live under `core/application/usecases/<domain>/`; workers are adapters that dispatch to them.

For the queue mechanics (claim, idempotency, lock keys) read [flows/job-queue.md](./flows/job-queue.md). This page is about the worker side.

## Components

```
adapters/workers/
├── pool.go                    generic pool: claim → dispatch → terminal write
├── handler.go                 Handler interface + HandlerResult + IsCrashClass
├── doc.go                     package overview
├── evaluation/                handler for KindEvaluation (ticket pipeline)
└── naokifileevaluation/       handler for KindNaokifileEvaluation (NAOKIFILE pipeline)
```

## Pool

`Pool` runs **one goroutine group per registered handler kind**. Each group calls `JobQueue.Claim` filtered to its own `job.Kind` so a backlog of slow jobs cannot starve a fast kind.

```go
pool := workers.NewPool(queue, workers.PoolConfig{}, logger)
pool.Register(evalHandler, /*size=*/4)
pool.Register(naokifileHandler, /*size=*/2)
pool.Run(ctx) // blocks until ctx cancels
```

Defaults:

| Field | Default | Notes |
|---|---|---|
| `WorkerID` | `naoki-worker` | Suffixed `-<kind>-<n>` per goroutine for the queue row. |
| `IdleBackoff` | 2s | Sleep after `ErrNoJob`. |
| `ErrorBackoff` | 5s | Sleep after a non-`ErrNoJob` claim error. |
| Handler size | 1 | Per-handler; supplied at `Register` time. |

`Register` is composition-root behaviour: calling twice for the same kind replaces the entry (last write wins).

## Handler interface

```go
type Handler interface {
    Kind() job.Kind
    Handle(ctx context.Context, j job.Job) (HandlerResult, error)
}

type HandlerResult struct {
    Status job.Status // Succeeded | Failed
    Note   string     // free text into queue row's note column
}
```

The handler decides *what* the terminal row looks like. The pool decides *whether* it's terminal at all.

## Failure semantics — the contract

Handler return value | Pool action | Queue effect
---|---|---
`(result, nil)` with `result.Status ∈ {Succeeded, Failed}` | `queue.Complete(result.Status, result.Note)` | terminal write, lock key released
`(_, err)` where `IsCrashClass(err)` | `queue.Fail(err)` | re-enqueue if `attempt < max_attempts`, else `Failed`
`(_, err)` and not crash-class | `queue.Complete(Failed, err)` | terminal `Failed`, no retry
`(_, context.Canceled)` | (no terminal write) | row already moved to `Cancelled` by `JobQueue.Cancel` — don't resurrect
`(result, nil)` with invalid Status | `queue.Complete(Failed, "invalid handler result status …")` | programming bug; record so row isn't re-claimed

The crash-class set is **exact** — see `adapters/workers/handler.go:IsCrashClass`. Today it is `output.ErrRuntimeUnavailable` and `output.ErrResourceExhausted`. Everything else is tool-class. See [error-handling.md](./error-handling.md) for the rationale.

## Handler registry

| `job.Kind` | Handler | Use case orchestrated | Status |
|---|---|---|---|
| `EVALUATION` | `adapters/workers/evaluation` | `tickets/evaluation/{process,apply,publish}` | live |
| `NAOKIFILE_EVALUATION` | `adapters/workers/naokifileevaluation` | `workspace/{evaluate_repo, propose_naokifile, build_image}` + `services/workspace` (resolver) | live |
| `EXECUTION` | — | (planned) | kind reserved, no handler |
| `DECOMPOSITION` | — | (planned) | kind reserved, no handler |
| `CODE_REVIEW` | — | (planned) | kind reserved, no handler |

A reserved kind without a handler simply never gets claimed — `Pool.Register` is the gate. The kind is recognised by `jobs.kind` CHECK constraint and `job.Kind.IsValid` so callers can enqueue without a code change once the handler exists.

## Existing handlers

### `evaluation/`

Orchestrates the ticket evaluation pipeline:
1. `process` — read project state, call LLM, score the ticket.
2. `apply` — persist verdict + complexity + confidence in a `WithTx` block.
3. `publish` — emit a comment back on the ticket.

Failure mode mapping is documented inline in `evaluation/handler.go`. Process errors are retryable, apply errors are terminal (compensation would duplicate state), publish errors collapse into `Succeeded` with a note (idempotent retry next run).

### `naokifileevaluation/`

Handles `KindNaokifileEvaluation`. Two-phase shape:

1. **Fast path** — call `workspace/evaluate_repo`. If a committed `NAOKIFILE` blob or a pre-existing virtual draft resolves cleanly, build the image and persist a Succeeded `repo_image_builds` row. Done.
2. **Agentic loop** — if neither source has bytes, propose a draft via the LLM, validate, upsert into `virtual_naokifiles`, evaluate again. On build failure, feed the error back to the next propose call. Bounded by `Config.MaxProposeAttempts` (default 3).

Tool-class errors stay inside the loop until the budget exhausts. Crash-class errors (LLM transport, infra) bubble out to the pool so the queue's own `MaxAttempts` retries the whole job.

See [flows/naokifile-evaluation.md](./flows/naokifile-evaluation.md) for the full picture.

## Stuck rows on shutdown

If a worker dies mid-`Handle` without a terminal write, the row stays `RUNNING` and its lock key is held. Recovery is **not** the worker's job — see the queue doc's "stuck `RUNNING` rows" section. The pool deliberately does *not* check `ctx.Err()` after the handler returns: a clean `Handle` result still gets a best-effort terminal write, and only an explicit `context.Canceled` from inside `Handle` is treated as "queue already moved this row".

## Adding a new handler kind

1. Add the kind to `core/domain/job/kind.go` (constant + `validKinds`).
2. Add the SQL CHECK migration so the queue accepts the new value.
3. Implement `workers.Handler`: `Kind()` returns the new value, `Handle()` calls one or more use cases, returns `HandlerResult` for terminal-write directives or `error` for queue-level decisions.
4. Register it in `presentation/service/internal/bootstrap/bootstrap.go` with a goroutine size matching the kind's parallelism budget.
5. Document the handler in this file's registry table and add a flow doc under `flows/` if the orchestration is non-trivial.
