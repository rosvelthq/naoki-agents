package giveup

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "give_up"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Signal that the task cannot be completed. Exits the loop with status GAVE_UP.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"reason": {Type: definition.SchemaString},
			},
			Required:             []string{"reason"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
