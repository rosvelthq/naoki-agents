package askclarification

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "ask_clarification"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Ask the human for clarification when the ticket is ambiguous, contradictory, or incomplete in a way that would cause the wrong result. State a specific question; the ticket is paused until a human responds. Exits with status NEEDS_CLARIFICATION.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"question": {Type: definition.SchemaString},
			},
			Required:             []string{"question"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
