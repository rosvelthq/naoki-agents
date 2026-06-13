# DELETE /v1/ticket-trackers/{ticketTrackerId}

Deletes a ticket tracker and its dependent data (per repository cascade rules). Trackers are listed via [list-project-ticket-trackers.md](./list-project-ticket-trackers.md) and inspected via [get-ticket-tracker.md](./get-ticket-tracker.md).

## Entry

Remove a tracker the project no longer uses. Irreversible at the API layer.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.DeleteTracker`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketTrackerId` |

## Handler (`DeleteTracker`)

1. Resolve project via `projectIDByTracker`; `404` if not found.
2. `forbid(projectID, "tickets", "delete")`.
3. `deleteTracker.Execute` with org and tracker IDs.
4. `204 No Content` on success.

## Use case `trackers/delete.Execute`

1. `TicketTrackerRepository.GetByID` — org ownership check.
2. `TicketTrackerRepository.Delete(ctx, trackerID)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketTrackerRepository` | `GetByID`, `Delete` | `get_by_id.go`, `delete.go` → `DELETE FROM tkt_trackers WHERE id = $1` |
| `PermissionEnforcer` | `CanInProject` | `forbid(projectID, "tickets", "delete")` |

Use case: missing tracker or wrong org → `tracker not found` → **400**. Delete with zero rows → wrapped error → **400**. Handler pre-check **404** when tracker absent before use case runs.

## Effects

Deletes tracker row (and DB-level dependents per adapter implementation). No job enqueue.

## Response

`204 No Content`

`400` on use-case failure; `404`/`403` from handler gates.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/tracker_delete.go` |
| Use case | `core/application/usecases/tickets/resources/trackers/delete/delete_tracker_usecase.go` |
