package mcptools

import (
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func makeConnect(client Client) tools.Func {
	return func(p map[string]interface{}) tools.Result {
		name := params.PStr(p, "name")
		command := params.PStr(p, "command")
		if name == "" {
			return tools.Fail("mcp_connect", "name is required")
		}
		if command == "" {
			return tools.Fail("mcp_connect", "command is required")
		}

		argsStr := params.PStr(p, "args")
		var args []string
		if argsStr != "" {
			args = splitArgs(argsStr)
		}

		srv, err := client.Connect(name, command, args, nil)
		if err != nil {
			return tools.Fail("mcp_connect", "connect %q: %v", name, err)
		}

		info := srv.Info()
		caps := srv.Capabilities()
		var features []string
		if caps.HasTools {
			features = append(features, "tools")
		}
		if caps.HasResources {
			features = append(features, "resources")
		}
		if caps.HasPrompts {
			features = append(features, "prompts")
		}
		if len(features) == 0 {
			features = append(features, "none")
		}

		return tools.Ok("mcp_connect", "Connected to %q (server: %s %s, capabilities: %s). Use mcp_list_tools to discover available tools.",
			name, info.Name, info.Version, strings.Join(features, ", "))
	}
}
