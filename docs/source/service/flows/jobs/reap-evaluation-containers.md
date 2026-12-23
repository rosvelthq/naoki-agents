# Goroutine: evaluation container reaper

Periodic sweep for containers left running after workers crash or hang. **Not** a job queue consumer.

## Entry

`main.go` when `deps.Infra.Reaper != nil`:

```go
go deps.Infra.Reaper.Run(workerCtx)
```

Reaper is constructed only inside the TICKETS_EVALUATION worker gate (`source/service/presentation/service/internal/bootstrap/wire/workers.go`):

- `evaluationworker.NewReaper` receives the Ecosystem runtime, job queue, and configured stale age.
- `workeractivitysvc.NewService(workerCtx, jobQueue, logger)` starts the heartbeat flush in `wire/workers.go`.
- Same prerequisites as evaluation worker: `JobsEnabled`, container runtime, VCS registry
- If evaluation disabled, `Reaper` stays nil — no background sweep

DECOMPOSITION and SEND_EMAIL do not use containers; this reaper does not apply to them.

## Run loop

`adapters/workers/evaluation/reaper.go` — `Reaper.Run`:

1. Log start with `interval` and `reap_age`
2. Wait `ReaperConfig.Interval` (default **60s**) or until `ctx` cancelled
3. `sweepOnce(ctx)`
4. Repeat

### sweepOnce

1. `EnvironmentsProvider.List` for each `naoki.phase` in `evaluation`, `execution`, `repository-initialization`, `naokifile_evaluation`, `smoke`
2. For each container, `shouldReap` decides removal:

| Case | Reap? |
|------|-------|
| `naoki.job_id` + job `RUNNING` + `last_activity_at` within `ReapAge` | No |
| `naoki.job_id` + job `RUNNING` + no activity for ≥ `ReapAge` (default **1h**) | Yes (crashed worker) |
| `naoki.job_id` + job `FINISHED` | Yes immediately (leaked container) |
| `naoki.job_id` + job `QUEUED` | No (worker not started) |
| No `naoki.job_id` (e.g. smoke) | Yes when `CreatedAt` ≥ `ReapAge` |

`ReapAge` (default **1h**, env `INTERNAL__JOBS__REAPER_STALE_AGE`) is **max worker inactivity** (stale age), not container uptime. Workers call `workeractivity.Touch` on job claim (`pool.go`), every **30s** while a handler runs, and on agent-loop turns/tool calls (`ticketloop.BroadcastRunEvents`). Pending IDs flush via `JobQueue.TouchActivityBatch` every **30s** — safe across load-balanced replicas (Postgres is source of truth).

## Pool / queue

Reads `orc_jobs.last_activity_at` via `JobQueue.GetByIDs` (batch per sweep). Writes heartbeats via `TouchActivityBatch`. Does not claim or complete jobs. On lookup failure, labeled containers are not reaped.

Labels include `naoki.job_id` for correlation. Sweeps are idempotent; single goroutine.

Evaluation [process](./run-ticket-evaluation.md) use case is responsible for normal teardown; the reaper is a safety net for crash recovery.

## Bootstrap registration

| Piece | Location |
|-------|----------|
| `NewReaper` | `wire/workers.go` (with evaluation handler) |
| `deps.Infra.Reaper` | returned struct field |
| Start reaper | `main.go` |
| Start heartbeat flush | `wire/workers.go` (`workeractivitysvc.NewService`) |

Tuning via `ReaperConfig{Interval, ReapAge}` or env `INTERNAL__JOBS__REAPER_STALE_AGE` (default **`1h`**; Go duration string).

## Effects

| Target | Change |
|--------|--------|
| Container runtime | forced removal of stale / leaked containers |
| Logs | warn/error on leaks and remove failures |

## Code index

| Area | Path |
|------|------|
| Reaper | `source/service/adapters/workers/evaluation/reaper.go` |
| Heartbeat | `source/service/core/application/services/jobs/workeractivity/workeractivity_service.go` |
| Tests | `source/service/adapters/workers/evaluation/reaper_test.go` |
| Container port | `source/service/core/ports/output/environments.go` (`List` by label) |
| Eval process (creates containers) | `source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/` |
| Bootstrap / main | `wire/workers.go`, `main.go` |
