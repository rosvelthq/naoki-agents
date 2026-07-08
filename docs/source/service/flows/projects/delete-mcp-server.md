# DELETE /v1/projects/{projectId}/mcp-servers/{name}

Deletes a project MCP server by slug `name`. Idempotent. In the same transaction it removes the `wsp_mcp_servers` row (FK `ON DELETE CASCADE` removes its `wsp_mcp_server_connections` row) and purges only the header secrets this server auto-minted (`secret://mcp/<name>/…`). Manual refs (e.g. `secret://naoki/…`) are never touched. Listed via [list-mcp-servers.md](./list-mcp-servers.md), set via [upsert-mcp-server.md](./upsert-mcp-server.md).

## Route availability

`projectRuntimeH` block in `routes.go`. The delete use case is wired only when the project secret vault is configured (it purges auto-minted header secrets).

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("mcp_server", "write")`

Route: `DELETE /v1/projects/{projectId}/mcp-servers/{name}` → `projectRuntimeH.DeleteMcpServer`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `name` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`projectruntime.Handler.DeleteMcpServer`)

`handlers/projectruntime/mcpservers.go`:

1. `uc.Execute(ctx, mcpdelete.Command{ ProjectID, Name })`
2. On error: `statusFor(err, 500)` → **404** for `ErrProjectNotFound`, else **500**
3. Success: **204** No Content

## Use case (`mcpdelete.UseCase.Execute`)

`usecases/projects/resources/mcpservers/delete/delete_mcpserver_execute.go`:

1. `projects.GetByID` — nil → `ErrProjectNotFound` → **404**
2. `repo.GetByName` — nil → idempotent **204** (no tx)
3. `txMgr.Begin` → `repo.Delete` → for each auto-minted header ref (`mcpserver.IsAutoVaultRef`) `vault.Delete(mcp_<server>_<key>)` → `tx.Commit`

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` |
| `output.MCPServerRepository` | `GetByName`, `Delete` | `mcpserverrepository/postgresql` |
| `output.ProjectSecretVault` | `Delete` | `projectsecretvault/postgresql` |
| `output.TxManager` | `Begin` | `txmanager/postgresql` |

## Effects

Removes the server row (+ cascaded connection) and its auto-minted header secrets, atomically.

## Response

- **204** No Content (including unknown server name)
- **404** project not found
- **500** get/delete failures
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectruntime/mcpservers.go` |
| Use case | `usecases/projects/resources/mcpservers/delete/delete_mcpserver_usecase.go` |
| Repo | `adapters/repositories/mcpserverrepository/postgresql/repository.go` |
