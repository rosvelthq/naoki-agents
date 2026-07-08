# GET /v1/projects/{projectId}/mcp-servers

Lists a project's configured MCP servers with metadata, header **refs** (never resolved values), and a computed `status`. In PR 1 the status is always `static` (no connection store yet). Servers are set via [upsert-mcp-server.md](./upsert-mcp-server.md) and removed via [delete-mcp-server.md](./delete-mcp-server.md).

## Route availability

`projectRuntimeH` block in `routes.go`, registered when `projectRuntimeH != nil`. The list use case has no vault dependency and is wired unconditionally.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("mcp_server", "read")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Headers | `Authorization`, `X-Organization-Id` |

## Handler (`projectruntime.Handler.ListMcpServers`)

`handlers/projectruntime/mcpservers.go`:

1. `uc.Execute(ctx, mcplist.Command{ ProjectID })`
2. `statusFor(err, 500)`
3. Map to `McpServerDTO` (`name, url, description, enabled, headers, status`)
4. **200** `{ "servers": [...] }`

## Use case (`mcplist.UseCase.Execute`)

`usecases/projects/resources/mcpservers/list/list_mcpservers_execute.go`:

1. `projects.GetByID` — nil → `ErrProjectNotFound` → **404**
2. `repo.ListByProject(ctx, p.ID)` → `output.MCPServerRepository`
3. `mcpserver.ComputeStatus(s, nil)` → `static` (PR 1); sort by name

## Adapters

- `output.MCPServerRepository.ListByProject` — `mcpserverrepository/postgresql`

## Effects

Read-only query against `wsp_mcp_servers`.

## Response

- **200** servers array (refs + computed status; no resolved values)
- **404** project not found
- **500** repo errors
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Handler | `handlers/projectruntime/mcpservers.go` |
| Use case | `usecases/projects/resources/mcpservers/list/list_mcpservers_usecase.go` |
| Repo | `adapters/repositories/mcpserverrepository/postgresql/repository.go` |
