# GET /v1/tickets/{ticketId}

Full ticket detail including description, assignment, and timestamps. Created via [create-ticket.md](./create-ticket.md); updated via [update-ticket.md](./update-ticket.md); status changed via [transition-ticket-status.md](./transition-ticket-status.md).

## Entry

Detail pane or agent context needs one ticket’s complete fields.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.GetTicket`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |

## Handler (`GetTicket`)

1. `projectIDByTicket` — `TicketRepository.GetByID`, then tracker for project; `404` if chain breaks.
2. `forbid(projectID, "tickets", "read")`.
3. `getTicket.Execute`; map `TicketDTO`; `200 OK`.

## Use case `tickets/get.Execute`

1. `TicketRepository.GetByID(ticketID)`.
2. `TicketTrackerRepository.GetByID(t.TicketTrackerID)` — org must match.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | `get_by_id.go` — single row from `tkt_tickets` |
| `TicketTrackerRepository` | `GetByID` | `get_by_id.go` — `tkt_trackers`; use case rejects when `organization_id != X-Organization-Id` |

`forbid(projectID, "tickets", "read")`. Handler `projectIDByTicket` uses the same repos (ticket → tracker → `project_id`); any break → **404** `"ticket not found"`. After RBAC, use-case errors (`get ticket`, `get tracker`, org mismatch masquerading as `ticket not found`) → **400**. No second permission check in the use case.

## Effects

Read-only.

## Response

`200 OK` — `TicketDTO`: `id`, `name`, `description`, `status`, `priority`, `confidence?`, `complexity?`, `assignedAgentId?`, `dueDate?`, `createdAt`, `updatedAt`

`401`/`403` from auth or `forbid`; middleware org errors before handler.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/get_ticket.go` |
| Use case | `core/application/usecases/tickets/resources/tickets/get/get_ticket_usecase.go` |
