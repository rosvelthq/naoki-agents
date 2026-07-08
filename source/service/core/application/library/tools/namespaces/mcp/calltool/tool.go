// Package calltool implements the mcp_call_tool meta-tool: it resolves
// one server lazily and invokes a named tool. A tool-level error
// (IsError) is returned to the model as content, not as an abort.
package calltool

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
