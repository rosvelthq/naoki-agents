# Job OUTBOUND_CHECK

Plans and delivers human-facing notifications for a scoped subject (today: ticket). Single-step job — no apply/publish pipeline.

## Entry

`orc_jobs.kind = 'OUTBOUND_CHECK'`. One worker goroutine registered from bootstrap.

**Who enqueues**

| Trigger | Service |
|---------|---------|
| Any successful ticket transition with cascade moves | `ticketmove.TicketMoveService.Move` |

Enqueue runs **inside the same DB transaction** as the transition when a job queue is wired (`ticketmove` receives non-nil `JobQueue`). Failure rolls back the status change.

HTTP doc: [transition-ticket-status.md](../tickets/transition-ticket-status.md).

Enqueue details (`ticketmove/svc_move.go` → `enqueueOutboundCheck`):

- `job.MarshalOutboundCheckPayload` — `{ "scope": { "kind", "value" } }` (today `TICKET` + ticket UUID)
- Idempotency + lock key: `outbound:{kind}:{value}` (dedupes repeated transitions on the same ticket)

## Pool lifecycle

Adapter: `adapters/workers/outboundcheck.Handler` (thin driving adapter).

1. `job.UnmarshalOutboundCheckPayload` — failure → `Complete(UNWORKABLE, "bad payload: …")`
2. `outbound/check.UseCase.Execute` — scope validation → scope planner → notifier
3. Use case outcome → `Complete(SUCCEEDED | UNWORKABLE, note)` or handler error → pool (`Failed` or crash-class `Fail` retry)

`IsHandleable` always passes (no snooze/block path).

## Handle

Single step: decode payload in handler → `check.Execute(Command{Scope})`:

1. Reject empty scope kind/value → `UNWORKABLE`
2. Lookup `OutboundScopePlanner` for scope kind → unsupported → `UNWORKABLE`
3. `Plan(ctx, scope)` — planner decides template + payload; `Stale: true` → `SUCCEEDED` (no notify)
4. `OutboundNotifier.Execute` — composite notifier service (ticket thread + optional email channel)

Plan/notify infrastructure errors propagate as handler `error` (terminal `Failed` unless crash-class).

## Bootstrap registration

`wire/workers.go` (outbound notifier block):

- Composite `notifier.Service` — channels: ticket adapter; optional email when SMTP configured
- Audience + audit recorders per `outbound.ScopeKind` (ticket scope today)
- `outbound.ScopeTicket` planner: `notifier/ticket.NewPlanner`
- `outboundcheck.NewUseCase(notifierSvc, planners)` + `pool.Register(outboundcheckworker.New(uc), 1)`
- `ticketmove.NewTicketMoveService(..., jobQueue, ...)` — `outboundEnable` when queue non-nil

Worker pool is always wired; enqueue only occurs when `JobQueue` is injected into ticket move.

## Effects

| Target | Change |
|--------|--------|
| Ticket thread / email (via notifier) | optional human notification |
| `tkt_events` | audit row when ticket scope recorder runs |
| `orc_jobs` | terminal FINISHED + log note |

No ticket status transition in the worker itself.

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/outboundcheck/handler.go` |
| Use case | `source/service/core/application/usecases/outbound/check/` |
| Payload | `source/service/core/domain/job/outbound_check_payload.go` |
| Enqueue | `source/service/core/application/services/ticketmove/svc_move.go` |
| Notifier service | `source/service/core/application/services/notifier/` |
| Ticket planner / audience | `source/service/core/application/services/notifier/ticket/` |
| Bootstrap | `wire/workers.go` |
| Pool | `source/service/adapters/workers/pool.go` |
