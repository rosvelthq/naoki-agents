package readfile

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "read_file"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Read line windows from up to 10 workspace files. A read enables stale-write protection for this agent run. Output includes line numbers, totals, has_more, and next offset; the line-number prefix is not part of the file content. Binary files are identified but not shown. The whole response is capped at 64 KB.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"path":      {Type: definition.SchemaString, Description: "Absolute or workspace-relative path."},
				"paths":     {Type: definition.SchemaArray, Description: "Up to 10 paths. Use either path or paths.", Items: &definition.ToolSchema{Type: definition.SchemaString}, MaxItems: definition.Ptr(10)},
				"offset":    {Type: definition.SchemaInteger, Description: "First 1-based line (default 1).", Minimum: definition.Ptr(float64(1))},
				"limit":     {Type: definition.SchemaInteger, Description: "Lines per file (default 400, max 2000).", Minimum: definition.Ptr(float64(1)), Maximum: definition.Ptr(float64(2000))},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
