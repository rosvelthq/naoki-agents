package gitensuretool

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "git_ensure"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Detect whether the workspace branch is behind its base (default_branch). " +
			"With update=true and a clean merge, merges origin/<base> and pushes the exec branch without force. " +
			"On behind without a clean in-place update, returns branch_behind + CTA to enqueue GIT_SYNC_BASE.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"base_branch": {
					Type:        definition.SchemaString,
					Description: "Base branch to sync from (link default_branch, e.g. main).",
				},
				"update": {
					Type:        definition.SchemaBoolean,
					Description: "If true, attempt an in-place merge when the environment is already RUNNING.",
				},
				"push_branch": {
					Type:        definition.SchemaString,
					Description: "Exec branch to push after a clean merge (defaults to current HEAD branch).",
				},
			},
			Required:             []string{"workspace", "base_branch"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
