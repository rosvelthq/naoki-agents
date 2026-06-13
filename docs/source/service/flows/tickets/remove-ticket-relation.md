# DELETE /v1/tickets/{ticketId}/relations/{relationId}

Deletes a relation by relation ID. Path `ticketId` is used only for handler project resolution and RBAC, not passed to the remove use case. Relations are listed via [list-ticket-relations.md](./list-ticket-relations.md); the add counterpart is [add-ticket-relation.md](./add-ticket-relation.md).

## Entry

Remove an incorrect or obsolete link between tickets.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.RemoveRelation`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId`, `relationId` |

No body. Note: `RemoveRelationRequest` in `dto.go` is unused by this handler (relation ID comes from path).

## Handler (`RemoveRelation`)

1. `projectIDByTicket(ticketId)` → `forbid(..., "tickets", "update")`.
2. `removeRelation.Execute` with `AccountID` and `RelationID` from path only.
3. `204 No Content`.

## Use case `relations/remove.Execute`

1. `TicketRepository.RemoveRelation(ctx, relationID)` only.
2. Code comment: org/ownership check deferred until `GetRelation` exists on the port.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | Handler gate only — `tkt_tickets` |
| `TicketTrackerRepository` | `GetByID` | Handler resolves `projectID` |
| `TicketRepository` | `RemoveRelation` | `relations.go` → `DELETE FROM tkt_relations WHERE id = $1`; zero rows → `relation not found` |

Handler RBAC: `forbid(projectID, "tickets", "update")`. Pre-check **404** / permission **401**/**403**/**500** same as other ticket mutations. Use case does **not** re-verify org ownership of the relation ID (port lacks `GetRelation`); `RemoveRelation` error (including not found) → handler **400**.

## Effects

Deletes relation row.

## Response

`204 No Content`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/relation_remove.go` |
| Use case | `core/application/usecases/tickets/resources/relations/remove/remove_relation_usecase.go` |
