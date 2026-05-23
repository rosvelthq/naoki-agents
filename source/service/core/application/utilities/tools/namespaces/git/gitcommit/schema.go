package gitcommit

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "git_commit"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Stage changes in a workspace and create one commit as naoki[bot]. With `paths` set, only those paths are staged; otherwise everything is staged. Pre-commit hooks run — failures come back as feedback so you can fix and retry. Returns the new HEAD SHA and any still-uncommitted changes.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"message":   {Type: definition.SchemaString, Description: "Commit subject (and optional body, separated by a blank line)."},
				"paths": {
					Type:        definition.SchemaArray,
					Description: "Optional explicit paths to stage. Omit to stage everything.",
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
				"allow_empty": {Type: definition.SchemaBoolean, Default: false},
			},
			Required:             []string{"workspace", "message"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
