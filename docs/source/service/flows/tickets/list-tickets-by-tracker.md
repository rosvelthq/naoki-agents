# GET /v1/ticket-trackers/{ticketTrackerId}/tickets

Paginated ticket summaries for one tracker. Tickets are created via [create-ticket.md](./create-ticket.md); individual detail via [get-ticket.md](./get-ticket.md).

## Entry

Board or list view loads tickets under a tracker.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.ListTickets`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketTrackerId` |
| Query | `offset`, `limit` (pagination defaults as in `httputil.PaginationFromRequest`) |

## Handler (`ListTickets`)

1. `projectIDByTracker` → `forbid(..., "tickets", "read")`.
2. `listTickets.Execute` with org, tracker ID, offset, limit.
3. Map to `TicketSummaryDTO` chunk; `200 OK`.

## Use case `tickets/list.Execute`

1. Load tracker; verify `OrganizationID`.
2. `TicketRepository.ListByTracker(ctx, trackerID, offset, limit)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketTrackerRepository` | `GetByID` | `tkt_trackers`; org mismatch → `tracker not found` |
| `TicketRepository` | `ListByTracker` | `list_by_tracker.go` — `tkt_tickets` where `ticket_tracker_id = $1`, `ORDER BY created_at DESC, id` |

`forbid(projectID, "tickets", "read")` after `projectIDByTracker` (**404** if tracker missing). Use-case tracker/org errors → **400**. Summary DTO omits `description` and assignment fields.

## Effects

Read-only.

## Response

`200 OK` — chunk of `{ id, name, status, priority, confidence?, complexity? }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/list_tickets.go` |
| Use case | `core/application/usecases/tickets/resources/tickets/list/list_tickets_usecase.go` |
