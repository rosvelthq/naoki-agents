package persist

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "git_persist"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Commit workspace changes as naoki[bot] and push them to the current exec branch. " +
			"Refuses secret-like paths (.env, *.pem, …). Known junk dirs (node_modules, vendor, …) are appended to .gitignore before staging. " +
			"Refuses .gitignore deltas that newly ignore .naoki/ (product contract). " +
			"Use this before done so work leaves the ephemeral environment. Prefer this over git_commit when changes must reach the remote.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"message":   {Type: definition.SchemaString, Description: "Commit subject (and optional body, separated by a blank line)."},
				"paths": {
					Type:        definition.SchemaArray,
					Description: "Optional explicit paths to stage. Omit to stage everything that passes gates.",
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
			},
			Required:             []string{"workspace", "message"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
