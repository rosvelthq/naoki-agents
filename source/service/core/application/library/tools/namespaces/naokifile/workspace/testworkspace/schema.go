package testworkspace

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "test_workspace_naokifile"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Run BUILD or SMOKE pipeline semantics against workspace .naoki/NAOKIFILE bytes. " +
			"Does not modify shared Lab head. SMOKE may return NOT_IMPLEMENTED when runtime smoke is unavailable.",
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
