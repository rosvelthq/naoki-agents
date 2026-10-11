package listtools

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime/tools/definition"
)

const Name = "mcp_list_tools"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List the tools a configured MCP server exposes. Call mcp_list_servers first to see valid server names.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"server": {Type: definition.SchemaString},
			},
			Required:             []string{"server"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
