package writefile

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "write_file"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Write content to a file in a workspace, overwriting it. Parent directories are created; native pods reject overwriting an unread or stale existing file for this agent run. " +
			"Writing .gitignore lines that ignore .naoki/ requires confirm_protected=true and a reason.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"path":      {Type: definition.SchemaString},
				"content":   {Type: definition.SchemaString},
				"confirm_protected": {
					Type:        definition.SchemaBoolean,
					Description: "Required true to write .gitignore patterns that ignore .naoki/ (extremely rare).",
				},
				"reason": {
					Type:        definition.SchemaString,
					Description: "Why ignoring .naoki/ is required when confirm_protected is true.",
				},
			},
			Required:             []string{"path", "content"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
