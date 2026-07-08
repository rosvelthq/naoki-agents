// Package mcptest provides fakes for the mcp meta-tool tests.
package mcptest

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// FakeServers implements interfaces.MCPServersService.
type FakeServers struct {
	Infos       []interfaces.MCPServerInfo
	Endpoint    output.MCPServerEndpoint
	EndpointErr error
}

var _ interfaces.MCPServersService = (*FakeServers)(nil)

func (f *FakeServers) ListForProject(context.Context, string, string) ([]interfaces.MCPServerInfo, error) {
	return f.Infos, nil
}
func (f *FakeServers) ListForOrg(context.Context, string) ([]interfaces.MCPServerInfo, error) {
	return f.Infos, nil
}
func (f *FakeServers) EndpointFor(context.Context, string, string, string) (output.MCPServerEndpoint, error) {
	return f.Endpoint, f.EndpointErr
}
func (f *FakeServers) EndpointForCatalog(context.Context, string, string) (output.MCPServerEndpoint, error) {
	return f.Endpoint, f.EndpointErr
}

// FakeProvider implements output.MCPProvider.
type FakeProvider struct {
	Tools   []output.MCPToolDescriptor
	Result  output.MCPToolResult
	ListErr error
	CallErr error
}

var _ output.MCPProvider = (*FakeProvider)(nil)

func (f *FakeProvider) ListTools(context.Context, output.MCPServerEndpoint) ([]output.MCPToolDescriptor, error) {
	return f.Tools, f.ListErr
}
func (f *FakeProvider) CallTool(context.Context, output.MCPServerEndpoint, string, json.RawMessage) (output.MCPToolResult, error) {
	return f.Result, f.CallErr
}
