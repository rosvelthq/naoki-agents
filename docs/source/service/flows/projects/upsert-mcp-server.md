# PUT /v1/mcp-servers/{name}

Registers or updates an **organization-scoped** MCP server in `wsp_mcp_servers`. Path slug `name`; body `{ url, description?, enabled?, is_org_scoped?, is_all_projects?, headers? }`. Header values are stored in `headers_cipher` (pgcrypto via `INTERNAL__SECRETS__PROJECT__KEY`); list/get expose keys only. OAuth credentials are never upsert inputs; when MCP OAuth is wired, a **best-effort** RFC 9728 discovery probe runs after a successful write and caches metadata on `wsp_mcp_server_connections` (probe failures do not fail the upsert). List via [list-mcp-servers.md](./list-mcp-servers.md); remove via [delete-mcp-server.md](./delete-mcp-server.md).

## Route availability

`projectRuntimeH` block in `routes.go` with `requirePerm("mcp_server", "write")`.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("mcp_server", "write")`.

## Request

| Part | Detail |
|------|--------|
| Path | `name` (slug `[a-z0-9-]`) |
| Body | `UpsertMcpServerRequest` — `url` required; `enabled` defaults true |

## Handler / use case

`handlers/projectruntime/mcpservers.go` → `UpsertMcpServer` → `mcpservers/upsert`:
1. `mcpserver.New(...)` validates name + `https://` URL
2. `repo.GetByName` — if a row exists, this is an update: `Upsert` **without** a quota check
3. If no row exists: `EntitlementsService.Check` with `FeatureMCPServers`, requested 1. Limit reached → **402**; no insert
4. `repo.Upsert` — masks header keys in `headers`, encrypts values into `headers_cipher` (fails if headers present and key empty)
5. Optional (OAuth client + connection store wired): `Discover(url)` → `UpsertDiscovery` for the persisted server id — ignored on error

## Adapters

| Port | Implementation |
|------|----------------|
| `output.MCPServerRepository` | `mcpserverrepository/postgresql` — `ON CONFLICT (organization_id, name)` |
| `output.MCPOAuthClient` (optional) | `mcpoauth/httpclient` |
| `output.MCPConnectionStore` (optional) | `mcpconnectionstore/postgresql` |

## Response

- **200** `{ name, url, enabled, is_org_scoped, is_all_projects }` (no header cleartext)
- **400** validation / missing pgcrypto key when headers set
- **402** `{ "error": "plan limit reached", "code": "plan_limit_reached", "feature": "mcp_servers", "limit", "current" }` (insert only)
