# GET /v1/tickets/{ticketId}/variable-overlays

Lists per-ticket overrides (`wsp_ticket_variable_overlays`) layered on project variables at resolve time. Writes: [upsert-ticket-variable-overlay.md](./upsert-ticket-variable-overlay.md), [delete-ticket-variable-overlay.md](./delete-ticket-variable-overlay.md). Active boot prefs: [patch-ticket-runtime-vars.md](./patch-ticket-runtime-vars.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → ticket org-scoped permission middleware (see `routes.go`).

## Handler

`handlers/tickets/variable_overlays.go` → `ListVariableOverlays` → `variableoverlays/list` use case.

## Response

**200** `{ "overlays": [{ repository_id, name, value_target, value?, sensitive, reference? }] }`
