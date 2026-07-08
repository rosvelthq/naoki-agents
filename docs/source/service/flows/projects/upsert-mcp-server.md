# PUT /v1/projects/{projectId}/mcp-servers/{name}

Registers or updates a project-scoped MCP server: slug `name` in the path, `{url, description?, enabled?, headers?}` in the body. Header literals are auto-vaulted and replaced by `secret://…` refs; the API never echoes resolved values. OAuth is **not** an input — it is discovered and system-managed. List via [list-mcp-servers.md](./list-mcp-servers.md); remove via [delete-mcp-server.md](./delete-mcp-server.md).

## Route availability

`projectRuntimeH` block in `routes.go`, registered when `projectRuntimeH != nil`. The upsert use case is wired only when the project secret vault is configured (`ProjectSecretKey`), since header literals are vaulted.

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("mcp_server", "write")` — write is admin-only (grants the agent external capabilities).

Route: `PUT /v1/projects/{projectId}/mcp-servers/{name}` → `projectRuntimeH.UpsertMcpServer`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `name` (slug `[a-z0-9-]`) |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | `{ "url": string, "description"?: string, "enabled"?: bool, "headers"?: {k:v} }` (`UpsertMcpServerRequest`) |
| Decode | invalid JSON → **400** before use case; `enabled` defaults to `true` when absent |

## Handler (`projectruntime.Handler.UpsertMcpServer`)

`handlers/projectruntime/mcpservers.go`:

1. Decode body; default `enabled=true`.
2. `uc.Execute(ctx, mcpupsert.Command{ ProjectID, Name, URL, Description, Enabled, Headers })`
3. On error: `statusFor(err, 400)` → **404** if `ErrProjectNotFound`, else **400**
4. Success: **200** `UpsertMcpServerResponse` `{ name, url, enabled, headers }` (headers are refs)

## Use case (`mcpupsert.UseCase.Execute`)

`usecases/projects/resources/mcpservers/upsert/upsert_mcpserver_execute.go`:

1. `mcpserver.New(...)` — validates slug name + `https://` URL → **400** on failure
2. `projects.GetByID` — nil → `ErrProjectNotFound` → **404**
3. `txMgr.Begin` → for each header: `secret://…` kept as-is; literal → `vault.Put(name=mcp_<server>_<key>, ref=secret://mcp/<server>/<key>, value)` and persist the ref
4. `repo.Upsert(txCtx, server)` with ref-only headers; `tx.Commit`

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` |
| `output.MCPServerRepository` | `Upsert` | `mcpserverrepository/postgresql` — `INSERT … ON CONFLICT (organization_id, project_id, name) DO UPDATE` |
| `output.ProjectSecretVault` | `Put` | `projectsecretvault/postgresql` |
| `output.TxManager` | `Begin` | `txmanager/postgresql` |

## Effects

Writes/updates one `wsp_mcp_servers` row (headers as refs) and vaults header literals, atomically.

## Response

- **200** `{ name, url, enabled, headers }` (refs only)
- **400** validation, JSON decode, or vault/repo errors
- **404** project not found
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectruntime/mcpservers.go` |
| DTO | `handlers/projectruntime/dto.go` |
| Use case | `usecases/projects/resources/mcpservers/upsert/upsert_mcpserver_usecase.go` |
| Domain | `core/domain/mcpserver/` |
| Repo | `adapters/repositories/mcpserverrepository/postgresql/repository.go` |
