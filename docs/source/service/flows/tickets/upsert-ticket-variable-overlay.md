# PUT /v1/tickets/{ticketId}/variable-overlays/{repositoryId}/{name}

Upserts one ticket overlay row for a `(repository, name, value_target)` slot. Same sensitive one-way rules as project variables (**409**). Sibling: [list-ticket-variable-overlays.md](./list-ticket-variable-overlays.md), [delete-ticket-variable-overlay.md](./delete-ticket-variable-overlay.md).

## Request body

`{ "value", "value_target", "sensitive"? }`

## Handler / use case

`handlers/tickets/variable_overlays.go` → `UpsertVariableOverlay` → `variableoverlays/upsert`.
Unlinked repository → **404** (`variable.ErrRepositoryNotLinked`).

## Response

- **200** overlay DTO
- **400** validation
- **404** ticket / unlinked repo
- **409** sensitive one-way
