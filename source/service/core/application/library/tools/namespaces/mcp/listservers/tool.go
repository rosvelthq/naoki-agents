// Package listservers implements the mcp_list_servers meta-tool: it
// lists the project's configured MCP servers (name, description, URL,
// computed status) without exposing headers or values.
package listservers

import (
	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
)

type Tool struct {
	servers   interfaces.MCPServersService
	orgID     string
	projectID string
}

func New(servers interfaces.MCPServersService, orgID, projectID string) *Tool {
	return &Tool{servers: servers, orgID: orgID, projectID: projectID}
}

var _ agentlooptools.Tool = (*Tool)(nil)
