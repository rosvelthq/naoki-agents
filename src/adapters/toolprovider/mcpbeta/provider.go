package mcpbeta

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.ToolProvider = (*Provider)(nil)

// Provider exposes MCP servers as meta-tools for the agent to interact with.
type Provider struct {
	configs map[string]ServerConfig
	mu      sync.RWMutex
	clients map[string]*Client
}

// New creates an MCP tool provider with the given server configurations.
func New(configs map[string]ServerConfig) *Provider {
	return &Provider{
		configs: configs,
		clients: make(map[string]*Client),
	}
}

// ListTools returns the meta-tool definitions that enable the agent to interact
// with MCP servers dynamically.
func (p *Provider) ListTools() []tool.Tool {
	return []tool.Tool{
		{
			Name:        "mcp_list_servers",
			Description: "List available MCP servers and their connection status.",
			Parameters:  tool.NewParameterSchema(json.RawMessage(`{"type": "object", "properties": {}}`)),
		},
		{
			Name:        "mcp_connect",
			Description: "Connect to an MCP server by name.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {"server": {"type": "string", "description": "Server name"}},
				"required": ["server"]
			}`)),
		},
		{
			Name:        "mcp_disconnect",
			Description: "Disconnect from an MCP server.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {"server": {"type": "string", "description": "Server name"}},
				"required": ["server"]
			}`)),
		},
		{
			Name:        "mcp_list_tools",
			Description: "List tools available on a connected MCP server.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {"server": {"type": "string", "description": "Server name"}},
				"required": ["server"]
			}`)),
		},
		{
			Name:        "mcp_call_tool",
			Description: "Call a tool on a connected MCP server.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"server":    {"type": "string", "description": "Server name"},
					"tool":      {"type": "string", "description": "Tool name"},
					"arguments": {"type": "object", "description": "Tool arguments"}
				},
				"required": ["server", "tool"]
			}`)),
		},
	}
}

// Execute dispatches a meta-tool call.
func (p *Provider) Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error) {
	switch toolName {
	case "mcp_list_servers":
		return p.listServers()
	case "mcp_connect":
		return p.connect(ctx, args)
	case "mcp_disconnect":
		return p.disconnect(args)
	case "mcp_list_tools":
		return p.listTools(ctx, args)
	case "mcp_call_tool":
		return p.callTool(ctx, args)
	default:
		return ports.ToolResult{}, fmt.Errorf("unknown MCP tool: %s", toolName)
	}
}

func (p *Provider) listServers() (ports.ToolResult, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var b strings.Builder
	for name, cfg := range p.configs {
		status := "disconnected"
		if cfg.Disabled {
			status = "disabled"
		} else if _, ok := p.clients[name]; ok {
			status = "connected"
		}
		fmt.Fprintf(&b, "%s: %s (%s)\n", name, status, cfg.Command)
	}

	if b.Len() == 0 {
		return ports.ToolResult{Success: true, Output: "No MCP servers configured."}, nil
	}
	return ports.ToolResult{Success: true, Output: b.String()}, nil
}

type serverArg struct {
	Server string `json:"server"`
}

func (p *Provider) connect(ctx context.Context, raw json.RawMessage) (ports.ToolResult, error) {
	var args serverArg
	if err := json.Unmarshal(raw, &args); err != nil {
		return ports.ToolResult{}, err
	}

	cfg, ok := p.configs[args.Server]
	if !ok {
		return ports.ToolResult{Success: false, Error: fmt.Sprintf("unknown server: %s", args.Server)}, nil
	}
	if cfg.Disabled {
		return ports.ToolResult{Success: false, Error: fmt.Sprintf("server %s is disabled", args.Server)}, nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if _, ok := p.clients[args.Server]; ok {
		return ports.ToolResult{Success: true, Output: fmt.Sprintf("Already connected to %s", args.Server)}, nil
	}

	client, err := newClient(ctx, cfg)
	if err != nil {
		return ports.ToolResult{Success: false, Error: fmt.Sprintf("connecting to %s: %v", args.Server, err)}, nil
	}

	p.clients[args.Server] = client
	return ports.ToolResult{Success: true, Output: fmt.Sprintf("Connected to %s", args.Server)}, nil
}

func (p *Provider) disconnect(raw json.RawMessage) (ports.ToolResult, error) {
	var args serverArg
	if err := json.Unmarshal(raw, &args); err != nil {
		return ports.ToolResult{}, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	client, ok := p.clients[args.Server]
	if !ok {
		return ports.ToolResult{Success: true, Output: fmt.Sprintf("Not connected to %s", args.Server)}, nil
	}

	client.Close()
	delete(p.clients, args.Server)
	return ports.ToolResult{Success: true, Output: fmt.Sprintf("Disconnected from %s", args.Server)}, nil
}

func (p *Provider) listTools(ctx context.Context, raw json.RawMessage) (ports.ToolResult, error) {
	var args serverArg
	if err := json.Unmarshal(raw, &args); err != nil {
		return ports.ToolResult{}, err
	}

	p.mu.RLock()
	client, ok := p.clients[args.Server]
	p.mu.RUnlock()

	if !ok {
		return ports.ToolResult{Success: false, Error: fmt.Sprintf("not connected to %s", args.Server)}, nil
	}

	tools, err := client.ListTools(ctx)
	if err != nil {
		return ports.ToolResult{Success: false, Error: err.Error()}, nil
	}

	var b strings.Builder
	for _, t := range tools {
		fmt.Fprintf(&b, "- %s: %s\n", t.Name, t.Description)
	}
	return ports.ToolResult{Success: true, Output: b.String()}, nil
}

type callToolArgs struct {
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
}

func (p *Provider) callTool(ctx context.Context, raw json.RawMessage) (ports.ToolResult, error) {
	var args callToolArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return ports.ToolResult{}, err
	}

	p.mu.RLock()
	client, ok := p.clients[args.Server]
	p.mu.RUnlock()

	if !ok {
		return ports.ToolResult{Success: false, Error: fmt.Sprintf("not connected to %s", args.Server)}, nil
	}

	result, err := client.CallTool(ctx, args.Tool, args.Arguments)
	if err != nil {
		return ports.ToolResult{Success: false, Error: err.Error()}, nil
	}

	return ports.ToolResult{Success: true, Output: result}, nil
}

// Close disconnects all connected MCP servers.
func (p *Provider) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for name, client := range p.clients {
		client.Close()
		delete(p.clients, name)
	}
}
