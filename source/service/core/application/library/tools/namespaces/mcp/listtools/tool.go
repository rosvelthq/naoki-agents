// Package listtools implements the mcp_list_tools meta-tool: it resolves
// one server lazily and returns its advertised tools (name, description,
// compact input schema). Tool descriptions are external, untrusted input
// and are wrapped as such.
package listtools

import (
	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/ports/output"
)

type Tool struct {
	provider  output.MCPProvider
	servers   interfaces.MCPServersService
	orgID     string
	projectID string
}

func New(provider output.MCPProvider, servers interfaces.MCPServersService, orgID, projectID string) *Tool {
	return &Tool{provider: provider, servers: servers, orgID: orgID, projectID: projectID}
}

var _ agentlooptools.Tool = (*Tool)(nil)
