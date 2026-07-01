# DELETE /v1/tickets/{ticketId}/members/{accountId}

Unassigns a person from a ticket. Counterpart of
[assign-ticket-member.md](./assign-ticket-member.md).

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.UnassignMember`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId`, `accountId` |

## Handler (`UnassignMember`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. `unassign.Execute` with ticket ID + account ID.
3. `200 OK` with the updated `{ ticketId, accountIds }`.

## Use case `members/unassign.Execute`

1. Ticket org guard.
2. `TicketMemberRepository.Remove(ticketID, accountID)` (no-op if not assigned).
3. Publish `TICKET_MEMBER_CHANGED` (action `REMOVED`).
4. Return the remaining member account IDs.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | `get_by_id.go` |
| `TicketMemberRepository` | `Remove` | `ticketmemberrepository/postgresql/repository.go` → `DELETE FROM tkt_ticket_members ...` |

## Response

`200 OK` — `{ "ticketId": "...", "accountIds": ["..."] }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/member_unassign.go` |
| Use case | `core/application/usecases/tickets/resources/members/unassign/unassign_member_usecase.go` |
