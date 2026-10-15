package gitdiff

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "git_diff"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Show the diff: small diffs come back whole, large ones as a per-file summary. Pass paths to see only those hunks, stat=true for the summary, or stat=false for the full diff (capped). Defaults to the recorded base SHA when ref is omitted.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"ref":       {Type: definition.SchemaString, Description: "Optional commit or ref; preserves the recorded-base default when omitted."},
				"paths": {
					Type:        definition.SchemaArray,
					Description: "Optional workspace paths. Providing paths returns unified hunks for those paths.",
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
				"stat": {Type: definition.SchemaBoolean, Description: "true: per-file summary; false: full diff. Unset: whole diff when small, summary when large."},
			},
			Required:             []string{"workspace"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
