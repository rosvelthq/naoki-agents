# GET /v1/mcp-servers

Lists the organization MCP catalog (`wsp_mcp_servers`) with metadata, masked header keys, scope flags, linked `project_ids`, and computed `status`. Upsert: [upsert-mcp-server.md](./upsert-mcp-server.md); delete: [delete-mcp-server.md](./delete-mcp-server.md).

## Route availability

`projectRuntimeH` block with `requirePerm("mcp_server", "read")`.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("mcp_server", "read")`.

## Handler / use case

`handlers/projectruntime/mcpservers.go` → `ListMcpServers` → `mcpservers/list` (`ListAll` + status from connection facts).

## Response

**200** `{ "servers": [{ name, url, description, enabled, is_org_scoped, is_all_projects, headers, project_ids, status }] }` — header values empty.
