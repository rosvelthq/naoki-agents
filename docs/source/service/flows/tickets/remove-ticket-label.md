# DELETE /v1/tickets/{ticketId}/labels

Removes a label from a ticket. Uses request body (not query) for the label name. Labels are listed via [list-ticket-labels.md](./list-ticket-labels.md); the add counterpart is [add-ticket-label.md](./add-ticket-label.md).

## Entry

Clear a tag from a ticket without deleting the ticket.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.RemoveLabel`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body JSON | `{ "label": "<string>" }` — required |

## Handler (`RemoveLabel`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. `removeLabel.Execute`.
3. `204 No Content`.

## Use case `labels/remove.Execute`

1. Ticket + tracker org guard.
2. `TicketRepository.RemoveLabel(ctx, ticketID, label)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | Org guard |
| `TicketTrackerRepository` | `GetByID` | Org guard |
| `TicketRepository` | `RemoveLabel` | `labels.go` → `DELETE FROM tkt_labels WHERE ticket_id AND label`; zero rows → `label not found` |

`forbid(projectID, "tickets", "update")`. DELETE with JSON body (not query). Missing label on ticket → **400**.

## Effects

Deletes label association.

## Response

`204 No Content`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/label_remove.go` |
| Use case | `core/application/usecases/tickets/resources/labels/remove/remove_label_usecase.go` |
