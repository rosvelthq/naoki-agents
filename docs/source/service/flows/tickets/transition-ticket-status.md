# POST /v1/tickets/{ticketId}/transition

Moves a ticket to a new workflow status, including cascade side effects (blocking/unblocking related tickets). When the ticket lands in **TODO**, the service may enqueue a `TICKETS_EVALUATION` job in the **same database transaction** — see [run-ticket-evaluation.md](../jobs/run-ticket-evaluation.md). Triggered from [get-ticket.md](./get-ticket.md) when the client initiates a status change; current state inspected via [get-ticket.md](./get-ticket.md).

## Entry

Workbench drag-and-drop or API-driven status change. This is the only HTTP path that triggers evaluation enqueue.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.TransitionTicket`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body JSON | `{ "status": "<domain status string>" }` — required |

## Handler (`TransitionTicket`)

1. `projectIDByTicket` → `forbid(..., "tickets", "transition")`.
2. Decode `TransitionRequest`; require non-empty `status`.
3. `ticketMove.Move(ctx, orgID, ticketID, ticket.MoveCommand{...})` — builds command with `Substatus = status`, `Actor` identity, `Reason = "transition"`.
4. On error: log; map `ErrTicketNotFound` → `404`, `ErrInvalidMove` → `400` (message), infra → `500` sanitized.
5. `200 OK` + `TicketSummaryDTO` (cascade events are not exposed on the wire today).

## Service `ticketmove.TicketMoveService.Move`

Path: `core/application/services/ticketmove/` (`svc_move.go`, `svc_cascade.go`).

1. `TicketRepository.GetByID` — ticket must exist.
2. `TicketTrackerRepository.GetByID` — tracker `OrganizationID` must match `orgID`.
3. Org substatus validation when substatus differs from builtin default.
4. Naoki on `TODO` without explicit agentic → set `agentic = QUEUED` on the command.
5. `TxManager.Begin` when configured (production bootstrap passes `tx`).
6. `moveWithCascade(txCtx, ticketID, cmd)` — `Ticket.ApplyMove` per step, `TicketRepository.Update`, blocking/unblocking/parent-done cascades (`svc_cascade.go`).
7. Reload ticket after transition.
8. **Enqueue branch:** if `evalEnqueuer != nil` and `t.Status == StatusTodo`, call `ticketmove.EvalEnqueuer.EnqueueIfWorkable(txCtx, ticketID)`; may apply a follow-up `ApplyMove` for `agentic = REEVALUATING` when re-enqueueing.
9. **Outbound:** when job queue is wired, enqueue `OUTBOUND_CHECK` (idempotent per ticket) inside the same tx — worker lifecycle: [run-outbound-check.md](../jobs/run-outbound-check.md).
10. `tx.Commit` on success; deferred rollback on failure.
11. Post-commit: broadcast `TICKET_STATUS_CHANGED` per move in the cascade result.

### Enqueue (same transaction)

`ticketmove.EvalEnqueuer.EnqueueIfWorkable` (not duplicated here — worker lifecycle: [run-ticket-evaluation.md](../jobs/run-ticket-evaluation.md)):

- Skips silently (`Enqueued: false`) unless ticket is **TODO** and assigned to the Naoki fullstack agent (`HasActiveAssignment`).
- Requires at least one VCS repo link on the project (`VCSRepositoryLinkRepository.ListByProject`).
- Builds `job.KindEvaluation` (`TICKETS_EVALUATION`) with idempotency key `ticket:{id}:tickets_evaluation`, `LockKey` `project:{projectId}`.
- `JobDispatchService.Enqueue` with `library/jobenqueue/ticketsevaluation.JobRequest` inserts the queue row.

If enqueue fails, the whole transaction rolls back and status change is not committed.

## Adapters

- `output.TicketRepository` — get/update (cascades use the same repo)
- `output.TicketTrackerRepository.GetByID`
- `output.OrgSubStatusRepository` (optional substatus registry)
- `output.TxManager` — begin/commit
- `output.VCSRepositoryLinkRepository.ListByProject` (enqueue)
- `JobDispatchService` via `ticketmove.EvalEnqueuer` (evaluation) and `services/ticketmove` (`outboundcheck.JobRequest`)
- `interfaces.BroadcastService` (post-commit)

## Effects

- Ticket status row(s) updated; possible cascade updates on related tickets.
- Optional `job` row for evaluation (linked doc above).
- Optional `OUTBOUND_CHECK` job row (deduped per ticket) — [run-outbound-check.md](../jobs/run-outbound-check.md).
- No direct LLM or Git calls in this HTTP handler.

## Response

`200 OK` — ticket summary after transition.

`400` invalid transition / substatus / agentic; `404` ticket not found or not in org scope; `403` missing `tickets:transition`; `500` infrastructure failure (sanitized message).

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/transition_ticket.go` |
| Service | `core/application/services/ticketmove/` |
| Domain apply | `core/domain/ticket/ticket.go` (`ApplyMove`), `core/domain/ticket/move.go` (`MoveCommand`) |
| Enqueue | `core/application/services/ticketmove/enqueue_eval.go` |
| Job doc | `../jobs/run-ticket-evaluation.md` |
