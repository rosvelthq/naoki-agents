package processstop

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "shell_process_stop"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Stop a background process started with shell_process_start (SIGTERM to the process group, then SIGKILL if needed).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"id":        {Type: definition.SchemaString, Description: "Process id from shell_process_start / shell_process_list."},
			},
			Required:             []string{"workspace", "id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (*Tool) ToHumanString(_ output.LLMToolCall) string {
	return "Stop background process"
}
