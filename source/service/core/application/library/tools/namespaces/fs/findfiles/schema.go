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
		Description: "Find workspace files with gitignore-aware globbing and compact TOON output. Supports ** and {a,b}; a pattern without / matches basenames at any depth. Returns totals and next offset.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"pattern":   {Type: definition.SchemaString, Description: "Glob pattern, e.g. *.go or src/**/*.ts"},
				"path":      {Type: definition.SchemaString, Description: "Search root path (default: workspace root)."},
				"limit":     {Type: definition.SchemaInteger, Description: "Page size (default 100, max 1000).", Minimum: definition.Ptr(float64(1)), Maximum: definition.Ptr(float64(1000))},
				"offset":    {Type: definition.SchemaInteger, Description: "Skip this many matching files.", Minimum: definition.Ptr(float64(0))},
				"sort":      {Type: definition.SchemaString, Description: "mtime (default, newest first) or name.", Enum: []any{"mtime", "name"}},
			},
			Required:             []string{"pattern"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
