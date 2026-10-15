package editfile

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "edit_file"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Atomically replace exact text in a workspace file. Native pods reject a file changed since this agent run last read it. By default this tool requires a unique match and reports line-numbered diagnostics for no-match or ambiguous edits. Use edits for an ordered all-or-nothing batch. " +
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
				"edits": {
					Type: definition.SchemaArray, Description: "Ordered all-or-nothing edits; each requires old_text and new_text and may set replace_all.",
					Items: &definition.ToolSchema{Type: definition.SchemaObject, Properties: map[string]*definition.ToolSchema{
						"old_text": {Type: definition.SchemaString}, "new_text": {Type: definition.SchemaString},
						"replace_all": {Type: definition.SchemaBoolean},
					}, Required: []string{"old_text", "new_text"}, AdditionalProperties: definition.Ptr(false)},
				},
				"confirm_protected": {
					Type:        definition.SchemaBoolean,
					Description: "Required true to add .gitignore patterns that ignore .naoki/ (extremely rare).",
				},
				"reason": {
					Type:        definition.SchemaString,
					Description: "Why ignoring .naoki/ is required when confirm_protected is true.",
				},
			},
			Required:             []string{"path"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
