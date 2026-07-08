package calltool

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "mcp_call_tool"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Call a tool on a configured MCP server. Use mcp_list_tools to discover tool names and their input schema.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"server": {Type: definition.SchemaString},
				"tool":   {Type: definition.SchemaString},
				"arguments": {
					Type:                 definition.SchemaObject,
					Properties:           map[string]*definition.ToolSchema{},
					AdditionalProperties: definition.Ptr(true),
				},
			},
			Required:             []string{"server", "tool"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
