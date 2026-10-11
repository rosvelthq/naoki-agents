package applypatch

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/definition"
)

const Name = "apply_patch"

func (*Tool) Schema() llm.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Apply a unified diff (patch -p1) inside a workspace. Returns the count of files changed.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"diff":      {Type: definition.SchemaString, Description: "Unified diff."},
			},
			Required:             []string{"workspace", "diff"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
