package writefile

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "write_file"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Write content to a file in a workspace, overwriting it. Parent directories are created.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"path":      {Type: definition.SchemaString},
				"content":   {Type: definition.SchemaString},
			},
			Required:             []string{"workspace", "path", "content"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
