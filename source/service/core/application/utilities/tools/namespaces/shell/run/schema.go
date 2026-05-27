package run

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "shell_run"

const (
	defaultTimeoutSeconds = 60
	maxTimeoutSeconds     = 300
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Run a shell command inside a workspace. Default timeout 60s, hard cap 300s.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"command":   {Type: definition.SchemaString},
				"timeout_seconds": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(maxTimeoutSeconds)),
					Default: float64(defaultTimeoutSeconds),
				},
			},
			Required:             []string{"workspace", "command"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
