package library

import (
	"context"
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	getticket "naokiagents/service/core/application/library/tools/namespaces/naoki/getticket"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	"naokiagents/service/core/ports/output"
)

type noopMCPProvider struct{}

func (noopMCPProvider) ListTools(context.Context, output.MCPServerEndpoint) ([]output.MCPToolDescriptor, error) {
	return nil, nil
}
func (noopMCPProvider) CallTool(context.Context, output.MCPServerEndpoint, string, json.RawMessage) (output.MCPToolResult, error) {
	return output.MCPToolResult{}, nil
}

type noopMCPServers struct{}

func (noopMCPServers) ListForProject(context.Context, string, string) ([]interfaces.MCPServerInfo, error) {
	return nil, nil
}
func (noopMCPServers) ListForOrg(context.Context, string) ([]interfaces.MCPServerInfo, error) {
	return nil, nil
}
func (noopMCPServers) EndpointFor(context.Context, string, string, string) (output.MCPServerEndpoint, error) {
	return output.MCPServerEndpoint{}, nil
}
func (noopMCPServers) EndpointForCatalog(context.Context, string, string) (output.MCPServerEndpoint, error) {
	return output.MCPServerEndpoint{}, nil
}

func TestExecutionLoopToolsIncludesNaokiTools(t *testing.T) {
	host := naoki.NewHost(ticketcontext.JobScope{ProjectID: "p-a", PrimaryTicketID: "t-1"}, ticketcontext.Repos{Log: output.Discard})
	tools := ExecutionLoopTools(nil, host, nil, nil, MCPDeps{}, nfworkspace.Deps{}, nil)
	var found bool
	for _, tool := range tools {
		if tool.Schema().Name == getticket.Name {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected naoki_get_ticket in execution loop tools")
	}
}

func TestExecutionLoopToolsInjectsMCPWhenConfigured(t *testing.T) {
	tools := ExecutionLoopTools(nil, nil, nil, nil, MCPDeps{
		Provider:  &noopMCPProvider{},
		Servers:   &noopMCPServers{},
		OrgID:     "org",
		ProjectID: "prj",
	}, nfworkspace.Deps{}, nil)
	var found bool
	for _, tool := range tools {
		if tool.Schema().Name == "mcp_list_servers" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected mcp_list_servers when MCP is configured")
	}
}

func TestExecutionLoopToolsSkipsMCPWhenNil(t *testing.T) {
	tools := ExecutionLoopTools(nil, nil, nil, nil, MCPDeps{}, nfworkspace.Deps{}, nil)
	for _, tool := range tools {
		if tool.Schema().Name == "mcp_list_servers" {
			t.Fatal("did not expect MCP tools when provider/servers are nil")
		}
	}
}
