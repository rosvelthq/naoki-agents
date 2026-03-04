package mcp

import (
	mcpTools "codara/adapters/mcp/tools"
	"codara/core/lib/tools"
)

// Provider implements tools.Provider for MCP tools.
// If client is nil, no MCP tools are exposed.
type Provider struct {
	registry *Registry
}

// NewProvider returns a tools.Provider exposing mcp_connect, mcp_list_tools, and mcp_call_tool.
func NewProvider(client *Client) *Provider {
	if client == nil {
		return &Provider{}
	}
	r := NewRegistry()
	mcpTools.RegisterMCP(r, newToolsClient(client))
	return &Provider{registry: r}
}

func (p *Provider) Specs() []tools.Spec {
	if p.registry == nil {
		return nil
	}
	return p.registry.Specs()
}

func (p *Provider) Execute(call tools.Call) tools.Result {
	if p.registry == nil {
		return tools.Fail(call.Tool, "MCP not configured")
	}
	return p.registry.Execute(call)
}

func (p *Provider) SystemPrompt() string {
	if p.registry == nil {
		return ""
	}
	return p.registry.SystemPrompt()
}
