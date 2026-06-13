# Goroutine: evaluation container reaper

Periodic sweep for evaluation-phase containers left running after TICKETS_EVALUATION workers crash or hang. **Not** a job queue consumer.

## Entry

`main.go` when `deps.Reaper != nil`:

```go
go deps.Reaper.Run(workerCtx)
```

Reaper is constructed only inside the TICKETS_EVALUATION worker gate (`bootstrap.go`):

- `evaluationworker.NewReaper(containerRuntime, ReaperConfig{}, nil)`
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

1. `EnvironmentsProvider.List(ctx, labels{"naoki.phase": "evaluation"})`
2. For each container:
   - Age &lt; `ReapAge` (default **10m**) → warn log only (“still alive — watching”)
   - Age ≥ `ReapAge` → warn “reaping leaked”, then `EnvironmentsProvider.Remove(containerID)` (ignore `ErrEnvironmentNotFound`)

Labels include `naoki.job_id` for correlation. Sweeps are idempotent; single goroutine, no per-job state.

Evaluation [process](./run-ticket-evaluation.md) use case is responsible for normal teardown; the reaper is a safety net for crash recovery.

## Pool / queue

No interaction with `orc_jobs`, `Claim`, `Complete`, or `Fail`.

## Bootstrap registration

| Piece | Location |
|-------|----------|
| `NewReaper` | `bootstrap.go` ~1037 (with evaluation handler) |
| `Dependencies.Reaper` | returned struct field |
| Start | `main.go` ~41–42 |

Tuning via `ReaperConfig{Interval, ReapAge}` (zeros → defaults in `withDefaults()`).

## Effects

| Target | Change |
|--------|--------|
| Container runtime | forced removal of stale eval containers |
| Logs | warn/error on leaks and remove failures |

## Code index

| Area | Path |
|------|------|
| Reaper | `source/service/adapters/workers/evaluation/reaper.go` |
| Tests | `source/service/adapters/workers/evaluation/reaper_test.go` |
| Container port | `source/service/core/ports/output/containerruntime.go` (`List` by label) |
| Eval process (creates containers) | `source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/` |
| Bootstrap / main | `bootstrap.go`, `main.go` |
