package mcptools

import "codara/core/lib/tools"

// RegisterMCP adds MCP tools to the sink.
func RegisterMCP(sink tools.Sink, client Client) {
	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "mcp_connect",
			Category:    "mcp",
			Description: "Connect to an MCP server. Once connected, use mcp_list_tools and mcp_call_tool to interact with it.",
			Parameters: []tools.Param{
				{Name: "name", Type: "string", Description: "Unique name for this server connection.", Required: true},
				{Name: "command", Type: "string", Description: "Command to start the MCP server (e.g. \"npx\", \"python\").", Required: true},
				{Name: "args", Type: "string", Description: "Space-separated arguments for the command (e.g. \"-y @modelcontextprotocol/server-filesystem /tmp\").", Required: false},
			},
		},
		Execute: makeConnect(client),
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "mcp_list_tools",
			Category:    "mcp",
			Description: "List available tools from a connected MCP server, or all connected servers if no name is given.",
			Parameters: []tools.Param{
				{Name: "server", Type: "string", Description: "Server name (from mcp_connect). Omit to list tools from all servers.", Required: false},
			},
		},
		Execute: makeListTools(client),
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "mcp_call_tool",
			Category:    "mcp",
			Description: "Invoke a tool on a connected MCP server.",
			Parameters: []tools.Param{
				{Name: "server", Type: "string", Description: "Server name (from mcp_connect).", Required: true},
				{Name: "tool", Type: "string", Description: "Tool name to invoke.", Required: true},
				{Name: "arguments", Type: "string", Description: "Tool arguments as a JSON object string (e.g. \"{\\\"path\\\": \\\"/tmp\\\"}\"). Omit for tools that take no arguments.", Required: false},
			},
		},
		Execute: makeCallTool(client),
	})
}
