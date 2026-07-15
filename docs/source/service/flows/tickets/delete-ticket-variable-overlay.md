# DELETE /v1/tickets/{ticketId}/variable-overlays/{repositoryId}/{name}

Deletes one overlay. Query `value_target` is required. Sibling: [list-ticket-variable-overlays.md](./list-ticket-variable-overlays.md), [upsert-ticket-variable-overlay.md](./upsert-ticket-variable-overlay.md).

## Handler / use case

`handlers/tickets/variable_overlays.go` → `DeleteVariableOverlay` → `variableoverlays/delete`.
Missing `value_target` / invalid enum → **400**. Idempotent **204**.

## Response

- **204** deleted (or already absent)
- **400** missing/invalid `value_target`
- **404** ticket not found
