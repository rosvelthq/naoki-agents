package findfiles

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const (
	Name         = "find_files"
	findFilesCap = 1000
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Find workspace files by glob pattern (prefer over list_dir when searching by name).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"pattern":   {Type: definition.SchemaString, Description: "Glob pattern, e.g. *.go or src/**/*.ts"},
				"path":      {Type: definition.SchemaString, Description: "Search root path (default: workspace root)."},
			},
			Required:             []string{"workspace", "pattern"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
