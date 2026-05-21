package done

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "done"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Signal that the work is complete across all workspaces you needed to touch. Exits the loop with status SUCCEEDED.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"summary": {Type: definition.SchemaString},
			},
			Required:             []string{"summary"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
