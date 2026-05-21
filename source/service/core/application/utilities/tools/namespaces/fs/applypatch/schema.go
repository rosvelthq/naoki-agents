package applypatch

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "apply_patch"

func (*Tool) Schema() output.ToolSchema {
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
