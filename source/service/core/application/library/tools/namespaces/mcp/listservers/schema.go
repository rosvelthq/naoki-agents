package listservers

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime/tools/definition"
)

const Name = "mcp_list_servers"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List the MCP servers configured for this project (name, description, url, status). Use mcp_list_tools to see a server's tools.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
