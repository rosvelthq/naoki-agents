package readfile

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/definition"
)

const Name = "read_file"

func (*Tool) Schema() llm.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Read a UTF-8 text file from a workspace. Returns at most 64 KiB.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"path":      {Type: definition.SchemaString, Description: "Absolute or workspace-relative path."},
			},
			Required:             []string{"workspace", "path"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
