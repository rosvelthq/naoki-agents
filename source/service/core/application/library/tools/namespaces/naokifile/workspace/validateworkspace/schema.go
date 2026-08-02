package validateworkspace

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "validate_workspace_naokifile"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Parse and domain-validate .naoki/NAOKIFILE from a ticket workspace. " +
			"Read-only: does not modify the repository's shared NAOKIFILE draft.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
			},
			Required:             []string{"workspace"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
