# PATCH /v1/tickets/{ticketId}

Partial update of ticket fields. Does not change workflow status (use [transition-ticket-status.md](./transition-ticket-status.md)). Inspect current state via [get-ticket.md](./get-ticket.md).

## Entry

Edit title, description, priority, or assign an agent without a status transition.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.UpdateTicket`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body JSON | Optional: `name`, `description`, `priority`, `assignedAgentId` (empty string clears assignment) |

All body fields optional; only provided fields apply.

## Handler (`UpdateTicket`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. Decode `UpdateTicketRequest`.
3. `updateTicket.Execute` with patch fields.
4. `200 OK` + `TicketSummaryDTO`.

## Use case `tickets/update.Execute`

1. Load ticket and tracker; org check.
2. Apply non-nil patch fields; set `UpdatedAt` if anything changed.
3. `TicketRepository.Update` only when `changed` is true.

## Adapters

- `output.TicketRepository.GetByID`, `Update`
- `output.TicketTrackerRepository.GetByID`

## Effects

Updates ticket row when fields differ. Assigning Naoki + later transitioning to TODO is required before evaluation enqueue (see transition flow).

## Response

`200 OK` — ticket summary fields (no `description` in summary DTO).

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/update_ticket.go` |
| Use case | `core/application/usecases/tickets/resources/tickets/update/update_ticket_usecase.go` |
