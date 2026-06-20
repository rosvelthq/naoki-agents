package listthreads

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "naoki_list_threads"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List discussion/worklog/review threads for a ticket.",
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
