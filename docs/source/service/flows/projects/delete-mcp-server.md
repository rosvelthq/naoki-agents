# DELETE /v1/mcp-servers/{name}

Deletes an organization MCP server by slug. Idempotent at the repository (unknown name is fine). FK `ON DELETE CASCADE` drops `wsp_mcp_server_connections` and `wsp_mcp_server_projects` rows. Listed via [list-mcp-servers.md](./list-mcp-servers.md); set via [upsert-mcp-server.md](./upsert-mcp-server.md).

## Route availability

`projectRuntimeH` block with `requirePerm("mcp_server", "write")`.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("mcp_server", "write")`.

## Handler / use case

`handlers/projectruntime/mcpservers.go` → `DeleteMcpServer` → `mcpservers/delete` → `repo.Delete(name)`.

No separate vault/table purge: header ciphertext lives on the server row and disappears with it.

## Response

- **204** No Content
- **500** delete failures
