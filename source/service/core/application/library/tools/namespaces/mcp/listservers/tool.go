// Package listservers implements the mcp_list_servers meta-tool: it
// lists the project's configured MCP servers (name, description, URL,
// computed status) without exposing headers or values.
package listservers

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/interfaces"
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
