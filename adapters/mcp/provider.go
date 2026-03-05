package mcp

import (
	"strings"

	mcpTools "codara/adapters/mcp/tools"
	"codara/core/lib/tools"
)

// Provider implements tools.Provider for MCP tools.
// If client is nil, no MCP tools are exposed.
type Provider struct {
	registry *Registry
	config   *Config // optional: for lazy connect and for listing preconfigured servers in system prompt
}

// NewProvider returns a tools.Provider exposing mcp_connect, mcp_list_tools, and mcp_call_tool.
func NewProvider(client *Client) *Provider {
	return NewProviderWithConfig(client, nil)
}

// NewProviderWithConfig is like NewProvider but with an optional config for lazy connect:
// when a tool is used for a server that is not yet connected, ConnectOne is tried so auth
// can be triggered on first use instead of at startup.
func NewProviderWithConfig(client *Client, config *Config) *Provider {
	if client == nil {
		return &Provider{}
	}
	r := NewRegistry()
	mcpTools.RegisterMCP(r, newToolsClient(client, config))
	return &Provider{registry: r, config: config}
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
	out := p.registry.SystemPrompt()
	if p.config != nil && len(p.config.ServerNames()) > 0 {
		names := p.config.ServerNames()
		out += "\n**Pre-configured MCP servers:** " + strings.Join(names, ", ") + ".\n"
		out += "When the user asks about data or actions from these services, use `mcp_list_tools` with param `server` set to the server name (e.g. `supabase`) to discover available tools, then use `mcp_call_tool` to run the appropriate tool. Do not ask the user for MCP or Supabase configuration; the servers are already configured.\n"
	}
	return out
}
