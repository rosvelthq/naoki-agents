package createrelation

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "naoki_create_relation"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Create a CHILD_OF or BLOCKED_BY relation between two tickets in the job organization. " +
			"At least one ticket must be the job primary ticket. BLOCKED_BY: from_ticket_id is the dependent, to_ticket_id is the blocker.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"from_ticket_id": {Type: definition.SchemaString, Description: "Source ticket UUID (dependent for BLOCKED_BY)."},
				"to_ticket_id":   {Type: definition.SchemaString, Description: "Target ticket UUID (blocker or parent)."},
				"type": {
					Type: definition.SchemaString,
					Enum: []any{"BLOCKED_BY", "CHILD_OF"},
				},
				"reason": {Type: definition.SchemaString, Description: "Why this relation is needed (audit trail)."},
			},
			Required:             []string{"from_ticket_id", "to_ticket_id", "type", "reason"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
