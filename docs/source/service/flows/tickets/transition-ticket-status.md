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
3. `transitionTicket.Transition(ctx, orgID, ticketID, ticket.Status(status))` — application **service**, not a thin use case.
4. On error: log + `400` with message.
5. `200 OK` + `TicketSummaryDTO` (cascade events are not exposed on the wire today).

## Service `core/application/services/tickets.Transition`

1. `TicketRepository.GetByID` — ticket must exist.
2. `TicketTrackerRepository.GetByID` — tracker `OrganizationID` must match `orgID`.
3. `TxManager.Begin` when configured (production bootstrap passes `tx`).
4. `ticket.TransitionService.TransitionWithCascade(txCtx, ticketID, next)` — domain rules, `TicketRepository.Update`, blocking/unblocking cascades (`transition_service.go`).
5. Reload ticket after transition.
6. **Enqueue branch:** if `enqueueEval != nil` and `t.Status == StatusTodo`, call `orchestrator/enqueue.Execute(txCtx, { TicketID })`.
7. `tx.Commit` on success; deferred rollback on failure.

### Enqueue (same transaction)

`enqueue.UseCase` (not duplicated here — worker lifecycle: [run-ticket-evaluation.md](../jobs/run-ticket-evaluation.md)):

- Skips silently (`Enqueued: false`) unless ticket is **TODO** and `assignedAgentId` is the Naoki fullstack agent ID.
- Requires at least one VCS repo link on the project (`VCSRepositoryLinkRepository.ListByProject`).
- Builds `job.KindEvaluation` with idempotency key `ticket:{id}:tickets_evaluation` (`enqueue.idempotency` lowercases `KindEvaluation`), `LockKey` `project:{projectId}`.
- `JobQueue.Enqueue` inserts the queue row.

If enqueue fails, the whole transaction rolls back and status change is not committed.

## Adapters

- `output.TicketRepository` — get/update via transition repo adapter
- `output.TicketTrackerRepository.GetByID`
- `output.TxManager` — begin/commit
- `output.VCSRepositoryLinkRepository.ListByProject` (enqueue)
- `output.JobQueue.Enqueue` (enqueue)

## Effects

- Ticket status row(s) updated; possible cascade updates on related tickets.
- Optional `job` row for evaluation (linked doc above).
- No direct LLM or Git calls in this HTTP handler.

## Response

`200 OK` — ticket summary after transition.

`400` invalid transition or enqueue failure; `404` ticket/tracker resolution failed; `403` missing `tickets:transition`.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/transition_ticket.go` |
| Service | `core/application/services/tickets/service.go` |
| Domain transition | `core/domain/ticket/transition_service.go` |
| Enqueue | `core/application/usecases/orchestrator/enqueue/use_case.go` |
| Job doc | `../jobs/run-ticket-evaluation.md` |
