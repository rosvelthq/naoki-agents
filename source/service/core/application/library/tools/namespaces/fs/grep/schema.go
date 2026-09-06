package grep

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "grep"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Search file contents with ripgrep (prefer over list_dir when looking for text). Returns matched lines with file:line prefixes.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"pattern":   {Type: definition.SchemaString},
				"path":      {Type: definition.SchemaString, Description: "Optional subdirectory to scope the search."},
				"glob":      {Type: definition.SchemaString, Description: "Optional ripgrep glob filter (legacy alias for include)."},
				"include":   {Type: definition.SchemaString, Description: "Optional glob include filter."},
				"exclude":   {Type: definition.SchemaString, Description: "Optional comma-separated glob exclude filters."},
			},
			Required:             []string{"workspace", "pattern"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
