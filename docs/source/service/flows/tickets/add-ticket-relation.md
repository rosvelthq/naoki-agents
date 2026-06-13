# POST /v1/tickets/{ticketId}/relations

Creates a directed relation from the path ticket to another ticket (`toTicketId`) with a type (e.g. blocks, child-of). Relations are visible via [list-ticket-relations.md](./list-ticket-relations.md) and removable via [remove-ticket-relation.md](./remove-ticket-relation.md).

## Entry

Model dependencies between tickets on the board.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.AddRelation`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` — becomes `fromTicketId` |
| Body JSON | `toTicketId`, `type` — both required |

## Handler (`AddRelation`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. `addRelation.Execute` with org, from ID, to ID, type.
3. `201 Created` — `{ "id": "<relationId>" }`.

## Use case `relations/add.Execute`

1. Load from-ticket and tracker; org check.
2. Build `ticket.Relation`; `TicketRepository.AddRelation` → relation ID.
3. If type is `child-of`, loads children of parent via `ListChildren` and may populate `DecomposedEvent` in the response struct (domain event; not returned on HTTP today).

## Adapters

| Port | Method | PostgreSQL (`ticketrepository/postgresql`) |
|------|--------|---------------------------------------------|
| `TicketRepository` | `GetByID` | `get_by_id.go` → `tkt_tickets` |
| `TicketTrackerRepository` | `GetByID` | `tickettrackerrepository/postgresql/get_by_id.go` → `tkt_trackers` |
| `TicketRepository` | `AddRelation` | `relations.go` → `INSERT INTO tkt_relations (...)` |
| `TicketRepository` | `ListChildren` | `relations.go` — `CHILD_OF` rows where `to_ticket_id = parent` |

Handler RBAC: `forbid(projectID, "tickets", "update")` via `PermissionEnforcer.CanInProject` (`401` missing account, `403` forbidden, `500` enforcer error). `projectIDByTicket` failure → **404** `"ticket not found"` (includes missing tracker). Body validation (`toTicketId`, `type`) → **400**. Use-case `ticket not found` (org mismatch on tracker) or `add relation` / `list children` DB errors → **400** with message. Success only → **201**.

## Effects

Inserts relation row. No job enqueue from this route.

## Response

`201 Created` — `{ "id" }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/relation_add.go` |
| Use case | `core/application/usecases/tickets/resources/relations/add/add_relation_usecase.go` |
