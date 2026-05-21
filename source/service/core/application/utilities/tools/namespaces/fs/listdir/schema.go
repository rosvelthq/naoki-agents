package listdir

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "list_dir"

const listDirCap = 1000

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List files under a path in a workspace. Non-recursive by default; capped at 1000 entries.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"path":      {Type: definition.SchemaString, Description: "Absolute or workspace-relative directory path."},
				"recursive": {Type: definition.SchemaBoolean},
			},
			Required:             []string{"workspace", "path"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
