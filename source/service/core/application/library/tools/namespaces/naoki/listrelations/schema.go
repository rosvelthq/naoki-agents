package listrelations

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime/tools/definition"
)

const Name = "naoki_list_relations"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List CHILD_OF and BLOCKED_BY relations for a ticket. Peers outside org scope are omitted.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id": {Type: definition.SchemaString},
			},
			Required:             []string{"ticket_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
