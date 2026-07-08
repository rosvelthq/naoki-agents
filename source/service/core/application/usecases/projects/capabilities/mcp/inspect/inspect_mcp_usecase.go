// Package inspect is the mcp-server `inspect` capability: it dials one
// server live and reports the truth of the moment — reachability, tool
// count, computed status. Unlike list (pure DB), inspect performs network
// I/O, so it needs the MCPProvider and is gated by mcp_server/write.
//
// PR 2 scope: dial + ListTools. OAuth discovery caching on a 401 probe is
// PR 3 (needs RFC 9728 parsing); until then an unauthorized server simply
// reports unreachable with the error.
package inspect

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase probes one MCP server. It uses the servers service to resolve a
// dial-ready endpoint and the provider to list tools; it persists nothing
// derived (live truth is returned, not stored).
type UseCase struct {
	projects output.ProjectRepository
	servers  interfaces.MCPServersService
	provider output.MCPProvider
}

func NewUseCase(projects output.ProjectRepository, servers interfaces.MCPServersService, provider output.MCPProvider) *UseCase {
	return &UseCase{projects: projects, servers: servers, provider: provider}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
