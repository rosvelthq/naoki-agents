package processlogs

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "shell_process_logs"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Read recent stdout/stderr from a background process started with shell_process_start (does not stop it).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"id":        {Type: definition.SchemaString, Description: "Process id from shell_process_start / shell_process_list."},
				"lines": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(500.0),
					Default: float64(80),
				},
			},
			Required:             []string{"workspace", "id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (*Tool) ToHumanString(_ output.LLMToolCall) string {
	return "Read process logs"
}
