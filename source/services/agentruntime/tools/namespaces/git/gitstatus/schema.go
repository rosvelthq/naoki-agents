package gitstatus

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/definition"
)

const Name = "git_status"

func (*Tool) Schema() llm.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Run `git status --porcelain` inside a workspace.",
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
