# POST /v1/tickets/{ticketId}/labels

Adds a label string to a ticket. Labels are visible via [list-ticket-labels.md](./list-ticket-labels.md) and removable via [remove-ticket-label.md](./remove-ticket-label.md).

## Entry

Tagging for filters, automation, or display on the board.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.AddLabel`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body JSON | `{ "label": "<string>" }` — required |

## Handler (`AddLabel`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. `addLabel.Execute` with org, ticket ID, label.
3. `204 No Content`.

## Use case `labels/add.Execute`

1. Ticket + tracker org guard (same pattern as other ticket mutations).
2. `TicketRepository.AddLabel(ctx, ticketID, label)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | `get_by_id.go` |
| `TicketTrackerRepository` | `GetByID` | `tickettrackerrepository/postgresql/get_by_id.go` |
| `TicketRepository` | `AddLabel` | `labels.go` → `INSERT INTO tkt_labels (ticket_id, label, created_at)` |

`forbid(projectID, "tickets", "update")`. Empty `label` in body → **400** before use case. Org guard: wrong org or missing ticket/tracker → use case `ticket not found` → **400** (handler already passed **404** only when `projectIDByTicket` fails). Duplicate label (unique constraint) surfaces as **400** via wrapped DB error.

## Effects

Label association row (implementation in ticket repository adapter).

## Response

`204 No Content`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/label_add.go` |
| Use case | `core/application/usecases/tickets/resources/labels/add/add_label_usecase.go` |
