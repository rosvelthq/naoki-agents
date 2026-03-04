package mcptools

import (
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func makeListTools(client Client) tools.Func {
	return func(p map[string]interface{}) tools.Result {
		serverName := params.PStr(p, "server")
		if serverName != "" {
			defs, err := client.ListTools(serverName)
			if err != nil {
				return tools.Fail("mcp_list_tools", "%v", err)
			}
			return tools.Ok("mcp_list_tools", "%s", formatToolDefs(serverName, defs))
		}

		names := client.ServerNames()
		if len(names) == 0 {
			return tools.Ok("mcp_list_tools", "No MCP servers connected. Use mcp_connect first.")
		}

		allTools, err := client.ListAllTools()
		if err != nil {
			return tools.Fail("mcp_list_tools", "%v", err)
		}
		var b strings.Builder
		for _, name := range names {
			b.WriteString(formatToolDefs(name, allTools[name]))
			b.WriteString("\n")
		}
		return tools.Ok("mcp_list_tools", "%s", strings.TrimSpace(b.String()))
	}
}
