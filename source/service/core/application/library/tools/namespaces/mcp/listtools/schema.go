package listtools

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "mcp_list_tools"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List a configured MCP server's tools as a lean name-and-summary TOON table. Pass names to fetch full input schemas only for selected tools. Call mcp_list_servers first to see valid server names.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"server": {Type: definition.SchemaString},
				"names": {
					Type:        definition.SchemaArray,
					Description: "Optional tool names whose full input schemas are needed.",
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
			},
			Required:             []string{"server"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
