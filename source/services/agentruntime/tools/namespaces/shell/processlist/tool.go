package processlist

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/definition"
)

const Name = "shell_process_list"

func (*Tool) Schema() llm.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "List background processes started via shell_process_start and current listening ports. " +
			"Call this before starting a server to avoid EADDRINUSE, and after start to confirm the port.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
			},
			Required:             []string{"workspace"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (*Tool) ToHumanString(_ llm.ToolCall) string {
	return "List background processes"
}
