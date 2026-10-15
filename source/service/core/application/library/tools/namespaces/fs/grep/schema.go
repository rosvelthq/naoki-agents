package grep

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "grep"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Search workspace text without depending on image binaries. Case-insensitive by default. " +
			"Returns compact grouped matches, totals, skipped binary/large counts, and pagination guidance. " +
			"Use mode=files to locate files before read_file; use literal=true for exact UI text or invalid-regex-like text.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace":   definition.WorkspaceField,
				"pattern":     {Type: definition.SchemaString, Description: "Regex or literal search text. Use either pattern or patterns."},
				"patterns":    {Type: definition.SchemaArray, Description: "Up to 5 independent patterns; output has one section per pattern.", Items: &definition.ToolSchema{Type: definition.SchemaString}, MaxItems: definition.Ptr(5)},
				"path":        {Type: definition.SchemaString, Description: "Optional subdirectory to scope the search."},
				"literal":     {Type: definition.SchemaBoolean, Description: "Treat pattern text literally instead of as RE2 regex."},
				"ignore_case": {Type: definition.SchemaBoolean, Description: "Case-insensitive matching (default true).", Default: true},
				"mode":        {Type: definition.SchemaString, Description: "lines (default), files, or count.", Enum: []any{"lines", "files", "count"}},
				"context":     {Type: definition.SchemaInteger, Description: "Context lines around matches (0-5, default 0).", Minimum: definition.Ptr(float64(0)), Maximum: definition.Ptr(float64(5))},
				"glob":        {Type: definition.SchemaString, Description: "Legacy alias for include."},
				"include":     {Type: definition.SchemaString, Description: "Optional comma-separated include globs."},
				"exclude":     {Type: definition.SchemaString, Description: "Optional comma-separated glob exclude filters."},
				"limit":       {Type: definition.SchemaInteger, Description: "Page size (default 50, max 500).", Minimum: definition.Ptr(float64(1)), Maximum: definition.Ptr(float64(500))},
				"offset":      {Type: definition.SchemaInteger, Description: "Skip this many matches or result rows.", Minimum: definition.Ptr(float64(0))},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
