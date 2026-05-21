package gitdiff

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "git_diff"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Run `git diff [ref]` inside a workspace. Defaults to the recorded base SHA when ref is omitted.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"ref":       {Type: definition.SchemaString},
			},
			Required:             []string{"workspace"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
