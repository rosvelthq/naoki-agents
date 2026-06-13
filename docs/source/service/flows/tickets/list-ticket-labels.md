# GET /v1/tickets/{ticketId}/labels

Paginated labels on a ticket. Labels are added via [add-ticket-label.md](./add-ticket-label.md) and removed via [remove-ticket-label.md](./remove-ticket-label.md).

## Entry

Display or edit label set for one ticket.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.ListLabels`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Query | `offset`, `limit` |

## Handler (`ListLabels`)

1. `projectIDByTicket` → `forbid(..., "tickets", "read")`.
2. `listLabels.Execute`; map to `LabelDTO` chunk; `200 OK`.

## Use case `labels/list.Execute`

1. Ticket + tracker org guard.
2. `TicketRepository.ListLabels(ctx, ticketID, offset, limit)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `ListLabels` | `labels.go` — `tkt_labels` for ticket, `ORDER BY label`, paginated total via window |
| `TicketTrackerRepository` | `GetByID` | Org guard |

`forbid(projectID, "tickets", "read")`. **200** chunk; empty list is valid.

## Effects

Read-only.

## Response

`200 OK` — `{ offset, limit, total, items: [{ "label" }] }`

`404`/`403` from handler gates; list failures → `400`.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/label_list.go` |
| Use case | `core/application/usecases/tickets/resources/labels/list/list_labels_usecase.go` |
