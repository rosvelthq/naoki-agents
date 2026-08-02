package testworkspace

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "test_workspace_naokifile"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Run an operation against the workspace copy of .naoki/NAOKIFILE. " +
			"Only BUILD executes today; the other operations answer OPERATION_UNAVAILABLE. " +
			"Does not modify the repository's shared NAOKIFILE draft.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"operation": {
					Type:        definition.SchemaString,
					Description: "BUILD, SMOKE, RUN, or BUILD_SERVE.",
					Enum:        []any{"BUILD", "SMOKE", "RUN", "BUILD_SERVE"},
				},
			},
			Required:             []string{"workspace", "operation"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
