package editfile

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "edit_file"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Replace text in a workspace file. By default this tool requires a unique match to avoid accidental edits. " +
			"Editing .gitignore to ignore .naoki/ requires confirm_protected=true and a reason.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace":            definition.WorkspaceField,
				"path":                 {Type: definition.SchemaString, Description: "Absolute or workspace-relative path."},
				"old_text":             {Type: definition.SchemaString, Description: "Text to find in the file."},
				"new_text":             {Type: definition.SchemaString, Description: "Replacement text."},
				"replace_all":          {Type: definition.SchemaBoolean, Description: "Replace every occurrence. Default false."},
				"expected_occurrences": {Type: definition.SchemaInteger, Description: "Optional guard: exact number of expected matches before editing.", Minimum: definition.Ptr(float64(1))},
				"confirm_protected": {
					Type:        definition.SchemaBoolean,
					Description: "Required true to add .gitignore patterns that ignore .naoki/ (extremely rare).",
				},
				"reason": {
					Type:        definition.SchemaString,
					Description: "Why ignoring .naoki/ is required when confirm_protected is true.",
				},
			},
			Required:             []string{"workspace", "path", "old_text", "new_text"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
