# DELETE /v1/tickets/{ticketId}

Deletes a single ticket. Created via [create-ticket.md](./create-ticket.md); inspected via [get-ticket.md](./get-ticket.md).

## Entry

Remove cancelled or mistaken ticket from the tracker.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.DeleteTicket`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |

## Handler (`DeleteTicket`)

1. `projectIDByTicket` → `forbid(..., "tickets", "delete")`.
2. `deleteTicket.Execute` with org and ticket ID.
3. `204 No Content`.

## Use case `tickets/delete.Execute`

1. Ticket + tracker load with org guard.
2. `TicketRepository.Delete(ctx, ticketID)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | Org guard |
| `TicketTrackerRepository` | `GetByID` | Org guard |
| `TicketRepository` | `Delete` | `delete.go` → `DELETE FROM tkt_tickets WHERE id = $1`; zero rows → `ticket not found` |

`forbid(projectID, "tickets", "delete")` — note **delete** action, not update. Dependent rows (`tkt_labels`, `tkt_relations`, `thr_ticket_threads` / cascaded `thr_*` where applicable) rely on DB `ON DELETE` cascades, not explicit adapter deletes.

## Effects

Deletes ticket row and cascaded dependents per schema.

## Response

`204 No Content`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/delete_ticket.go` |
| Use case | `core/application/usecases/tickets/resources/tickets/delete/delete_ticket_usecase.go` |
