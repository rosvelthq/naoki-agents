# GET /v1/tickets/{ticketId}/members

Lists the account IDs of people assigned to a ticket.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.ListMembers`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |

## Handler (`ListMembers`)

1. `projectIDByTicket` → `forbid(..., "tickets", "read")`.
2. `list.Execute` with ticket ID.
3. `200 OK` with `{ ticketId, accountIds }`.

## Use case `members/list.Execute`

1. Ticket org guard.
2. `TicketMemberRepository.ListAccountIDsByTicketID(ticketID)`.

The same account IDs are also embedded as `assignedMemberIds` on the ticket in
[get-ticket.md](./get-ticket.md) and [list-tickets-by-tracker.md](./list-tickets-by-tracker.md).

## Response

`200 OK` — `{ "ticketId": "...", "accountIds": ["..."] }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/member_list.go` |
| Use case | `core/application/usecases/tickets/resources/members/list/list_members_usecase.go` |
