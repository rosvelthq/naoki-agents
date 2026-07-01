# POST /v1/tickets/{ticketId}/members

Assigns a person (an organization account that is a member of the ticket's
project) to a ticket. A ticket may have many people assigned. People are
listed via [list-ticket-members.md](./list-ticket-members.md) and removed via
[unassign-ticket-member.md](./unassign-ticket-member.md).

Unlike an assigned agent (one per ticket, drives automated execution), member
assignees never trigger jobs — they are purely for ownership/collaboration on
tickets a person works manually.

## Entry

A person takes (or is given) a ticket to work manually.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.AssignMember`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body JSON | `{ "accountId": "<uuid>" }` — required |

## Handler (`AssignMember`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. Reject empty `accountId` → **400**.
3. `assign.Execute` with ticket ID + account ID.
4. `200 OK` with the updated `{ ticketId, accountIds }`.

## Use case `members/assign.Execute`

1. Ticket + tracker org guard.
2. `ProjectMemberRepository.Get(projectID, accountID)` — nil → `ErrAssigneeNotProjectMember` (**400**).
3. `TicketMemberRepository.Add(ticketID, accountID)` (idempotent).
4. Publish `TICKET_MEMBER_CHANGED` (action `ADDED`) so the assignee is notified.
5. Return the current member account IDs.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | `get_by_id.go` |
| `TicketTrackerRepository` | `GetByID` | `tickettrackerrepository/postgresql/get_by_id.go` |
| `ProjectMemberRepository` | `Get` | `projectmemberrepository/postgresql/get.go` |
| `TicketMemberRepository` | `Add` | `ticketmemberrepository/postgresql/repository.go` → `INSERT INTO tkt_ticket_members ... ON CONFLICT DO NOTHING` |

## Effects

A `tkt_ticket_members` row and a realtime `TICKET_MEMBER_CHANGED` broadcast on
the ticket's tracker channel.

## Response

`200 OK` — `{ "ticketId": "...", "accountIds": ["..."] }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/member_assign.go` |
| Use case | `core/application/usecases/tickets/resources/members/assign/assign_member_usecase.go` |
