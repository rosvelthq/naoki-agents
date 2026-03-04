package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

// Provider implements tools.Provider for MCP meta-tools (connect, list, call).
// If client is nil, no MCP tools are exposed.
type Provider struct {
	client *Client
}

// NewProvider returns a tools.Provider that exposes mcp_connect, mcp_list_tools, mcp_call_tool.
func NewProvider(client *Client) *Provider {
	return &Provider{client: client}
}

func (p *Provider) Specs() []tools.Spec {
	if p.client == nil {
		return nil
	}
	return []tools.Spec{
		{
			Name:        "mcp_connect",
			Category:    "mcp",
			Description: "Connect to an MCP server. Once connected, use mcp_list_tools and mcp_call_tool to interact with it.",
			Parameters: []tools.Param{
				{Name: "name", Type: "string", Description: "Unique name for this server connection.", Required: true},
				{Name: "command", Type: "string", Description: "Command to start the MCP server (e.g. \"npx\", \"python\").", Required: true},
				{Name: "args", Type: "string", Description: "Space-separated arguments for the command (e.g. \"-y @modelcontextprotocol/server-filesystem /tmp\").", Required: false},
			},
		},
		{
			Name:        "mcp_list_tools",
			Category:    "mcp",
			Description: "List available tools from a connected MCP server, or all connected servers if no name is given.",
			Parameters: []tools.Param{
				{Name: "server", Type: "string", Description: "Server name (from mcp_connect). Omit to list tools from all servers.", Required: false},
			},
		},
		{
			Name:        "mcp_call_tool",
			Category:    "mcp",
			Description: "Invoke a tool on a connected MCP server.",
			Parameters: []tools.Param{
				{Name: "server", Type: "string", Description: "Server name (from mcp_connect).", Required: true},
				{Name: "tool", Type: "string", Description: "Tool name to invoke.", Required: true},
				{Name: "arguments", Type: "string", Description: "Tool arguments as a JSON object string (e.g. \"{\\\"path\\\": \\\"/tmp\\\"}\"). Omit for tools that take no arguments.", Required: false},
			},
		},
	}
}

func (p *Provider) Execute(call tools.Call) tools.Result {
	if p.client == nil {
		return tools.Fail(call.Tool, "MCP not configured")
	}

	switch call.Tool {
	case "mcp_connect":
		return p.execConnect(call)
	case "mcp_list_tools":
		return p.execListTools(call)
	case "mcp_call_tool":
		return p.execCallTool(call)
	default:
		return tools.Fail(call.Tool, "unknown MCP tool")
	}
}

func (p *Provider) execConnect(call tools.Call) tools.Result {
	name := params.PStr(call.Params, "name")
	command := params.PStr(call.Params, "command")
	if name == "" {
		return tools.Fail(call.Tool, "name is required")
	}
	if command == "" {
		return tools.Fail(call.Tool, "command is required")
	}

	argsStr := params.PStr(call.Params, "args")
	var args []string
	if argsStr != "" {
		args = splitArgs(argsStr)
	}

	srv, err := p.client.Connect(name, command, args, nil)
	if err != nil {
		return tools.Fail(call.Tool, "connect %q: %v", name, err)
	}

	info := srv.Info()
	caps := srv.Capabilities()
	var features []string
	if caps.Tools != nil {
		features = append(features, "tools")
	}
	if caps.Resources != nil {
		features = append(features, "resources")
	}
	if caps.Prompts != nil {
		features = append(features, "prompts")
	}

	return tools.Ok(call.Tool, "Connected to %q (server: %s %s, capabilities: %s). Use mcp_list_tools to discover available tools.",
		name, info.Name, info.Version, strings.Join(features, ", "))
}

func (p *Provider) execListTools(call tools.Call) tools.Result {
	serverName := params.PStr(call.Params, "server")

	if serverName != "" {
		defs, err := p.client.ListTools(serverName)
		if err != nil {
			return tools.Fail(call.Tool, "%v", err)
		}
		return tools.Ok(call.Tool, "%s", formatToolDefs(serverName, defs))
	}

	names := p.client.ServerNames()
	if len(names) == 0 {
		return tools.Ok(call.Tool, "No MCP servers connected. Use mcp_connect first.")
	}

	allTools, err := p.client.ListAllTools()
	if err != nil {
		return tools.Fail(call.Tool, "%v", err)
	}
	var b strings.Builder
	for _, name := range names {
		b.WriteString(formatToolDefs(name, allTools[name]))
		b.WriteString("\n")
	}
	return tools.Ok(call.Tool, "%s", strings.TrimSpace(b.String()))
}

func (p *Provider) execCallTool(call tools.Call) tools.Result {
	serverName := params.PStr(call.Params, "server")
	toolName := params.PStr(call.Params, "tool")
	if serverName == "" {
		return tools.Fail(call.Tool, "server is required")
	}
	if toolName == "" {
		return tools.Fail(call.Tool, "tool is required")
	}

	var arguments map[string]any
	argsStr := params.PStr(call.Params, "arguments")
	if argsStr != "" {
		if err := json.Unmarshal([]byte(argsStr), &arguments); err != nil {
			return tools.Fail(call.Tool, "invalid arguments JSON: %v", err)
		}
	}

	resp, err := p.client.CallTool(serverName, toolName, arguments)
	if err != nil {
		return tools.Fail(call.Tool, "%v", err)
	}

	output := formatCallResponse(resp)
	if resp.IsError {
		return tools.Fail(call.Tool, "%s", output)
	}
	return tools.Ok(call.Tool, "%s", output)
}

func (p *Provider) SystemPrompt() string {
	if p.client == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("### Mcp\n\n")
	for _, s := range p.Specs() {
		b.WriteString(fmt.Sprintf("**%s** — %s\n", s.Name, s.Description))
		for _, param := range s.Parameters {
			req := ""
			if param.Required {
				req = ", required"
			}
			b.WriteString(fmt.Sprintf("  - `%s` (%s%s): %s\n", param.Name, param.Type, req, param.Description))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func formatToolDefs(serverName string, defs []ToolDef) string {
	if len(defs) == 0 {
		return fmt.Sprintf("[%s] No tools available.", serverName)
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("[%s] %d tool(s):\n", serverName, len(defs)))
	for _, t := range defs {
		desc := t.Description
		if desc == "" {
			desc = "(no description)"
		}
		b.WriteString(fmt.Sprintf("  - %s: %s\n", t.Name, desc))
		if len(t.InputSchema) > 0 {
			var schema map[string]any
			if json.Unmarshal(t.InputSchema, &schema) == nil {
				if props, ok := schema["properties"].(map[string]any); ok {
					required := toStringSlice(schema["required"])
					for pname, pval := range props {
						pmap, _ := pval.(map[string]any)
						ptype, _ := pmap["type"].(string)
						pdesc, _ := pmap["description"].(string)
						req := ""
						if contains(required, pname) {
							req = ", required"
						}
						b.WriteString(fmt.Sprintf("      %s (%s%s): %s\n", pname, ptype, req, pdesc))
					}
				}
			}
		}
	}
	return b.String()
}

func formatCallResponse(resp *ToolCallResponse) string {
	if resp == nil || len(resp.Content) == 0 {
		return "(no output)"
	}
	var parts []string
	for _, c := range resp.Content {
		switch c.Type {
		case "text":
			parts = append(parts, c.Text)
		case "image":
			parts = append(parts, fmt.Sprintf("[image: %s, %d bytes]", c.MimeType, len(c.Data)))
		case "resource":
			parts = append(parts, fmt.Sprintf("[resource: %s]", c.URI))
		default:
			parts = append(parts, fmt.Sprintf("[%s content]", c.Type))
		}
	}
	return strings.Join(parts, "\n")
}

// splitArgs splits a space-separated string into args, respecting double-quoted groups.
func splitArgs(s string) []string {
	var args []string
	var current strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case r == ' ' && !inQuote:
			if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		args = append(args, current.String())
	}
	return args
}

func toStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func contains(ss []string, s string) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}
