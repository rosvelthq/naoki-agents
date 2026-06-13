# GET /v1/tickets/{ticketId}/relations

Paginated relations where the given ticket participates (from or to, per repository query). Relations are created via [add-ticket-relation.md](./add-ticket-relation.md) and removed via [remove-ticket-relation.md](./remove-ticket-relation.md).

## Entry

Show linked tickets and dependency edges.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.ListRelations`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Query | `offset`, `limit` |

## Handler (`ListRelations`)

1. `projectIDByTicket` → `forbid(..., "tickets", "read")`.
2. `listRelations.Execute`; map `RelationDTO` chunk; `200 OK`.

## Use case `relations/list.Execute`

1. Ticket + tracker org guard.
2. `TicketRepository.ListRelations(ctx, ticketID, offset, limit)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID`, `ListRelations` | `relations.go` — rows where `from_ticket_id = $1 OR to_ticket_id = $1`, ordered `created_at ASC` |
| `TicketTrackerRepository` | `GetByID` | Org guard |

`forbid(projectID, "tickets", "read")`. Returns both incoming and outgoing edges for the path ticket.

## Effects

Read-only.

## Response

`200 OK` — items: `{ id, fromTicketId, toTicketId, type }`

Paginated chunk mirrors `ListLabels` / `ListThreads` (`offset`, `limit`, `total`).

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/relation_list.go` |
| Use case | `core/application/usecases/tickets/resources/relations/list/list_relations_usecase.go` |
