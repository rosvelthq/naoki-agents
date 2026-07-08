// Package mcp groups the MCP meta-tools (mcp_list_servers,
// mcp_list_tools, mcp_call_tool) for injection into agent loops. The
// toolset is static: server tool schemas enter the context only when the
// agent calls mcp_list_tools, never flattened into the system prompt.
package mcp

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/calltool"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/listservers"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/listtools"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// Tools returns the MCP meta-tools bound to a project. Resolution is lazy
// per call via the service; with zero configured servers, mcp_list_servers
// simply reports "no servers" at no prior cost.
func Tools(provider output.MCPProvider, servers interfaces.MCPServersService, orgID, projectID string) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{
		listservers.New(servers, orgID, projectID),
		listtools.New(provider, servers, orgID, projectID),
		calltool.New(provider, servers, orgID, projectID),
	}
}
