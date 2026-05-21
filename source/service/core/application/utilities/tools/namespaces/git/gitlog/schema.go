package gitlog

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const (
	Name           = "git_log"
	defaultCommits = 10
	maxCommits     = 100
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Show git commit history.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"count": {
					Type:        definition.SchemaInteger,
					Description: "Maximum commits to show (default 10).",
					Minimum:     definition.Ptr(float64(1)),
					Maximum:     definition.Ptr(float64(maxCommits)),
					Default:     float64(defaultCommits),
				},
				"oneline":   {Type: definition.SchemaBoolean, Description: "Show condensed one-line format."},
				"ref":       {Type: definition.SchemaString, Description: "Optional commit or ref to start from."},
				"file_path": {Type: definition.SchemaString, Description: "Optional path filter."},
			},
			Required:             []string{"workspace"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
