package mcptools

import (
	"encoding/json"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func makeCallTool(client Client) tools.Func {
	return func(p map[string]interface{}) tools.Result {
		serverName := params.PStr(p, "server")
		toolName := params.PStr(p, "tool")
		if serverName == "" {
			return tools.Fail("mcp_call_tool", "server is required")
		}
		if toolName == "" {
			return tools.Fail("mcp_call_tool", "tool is required")
		}

		var arguments map[string]any
		argsStr := params.PStr(p, "arguments")
		if argsStr != "" {
			if err := json.Unmarshal([]byte(argsStr), &arguments); err != nil {
				return tools.Fail("mcp_call_tool", "invalid arguments JSON: %v", err)
			}
		}

		resp, err := client.CallTool(serverName, toolName, arguments)
		if err != nil {
			return tools.Fail("mcp_call_tool", "%v", err)
		}

		output := formatCallResponse(resp)
		if resp != nil && resp.IsError {
			return tools.Fail("mcp_call_tool", "%s", output)
		}
		return tools.Ok("mcp_call_tool", "%s", output)
	}
}
