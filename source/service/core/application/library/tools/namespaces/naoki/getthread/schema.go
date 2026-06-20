package getthread

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "naoki_get_thread"

const (
	defaultMessageLimit = 30
	maxMessageLimit     = 50
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Read a thread and its messages after resolving the parent ticket org scope.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"thread_id": {Type: definition.SchemaString},
				"message_limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(maxMessageLimit)),
					Default: float64(defaultMessageLimit),
				},
			},
			Required:             []string{"thread_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
