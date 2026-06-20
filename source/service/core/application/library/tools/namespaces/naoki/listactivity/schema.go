package listactivity

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "naoki_list_activity"

const (
	defaultLimit = 25
	maxLimit     = 50
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List recent append-only ticket events (moves, evaluations, executions, reviews).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id": {Type: definition.SchemaString},
				"limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(maxLimit)),
					Default: float64(defaultLimit),
				},
			},
			Required:             []string{"ticket_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
