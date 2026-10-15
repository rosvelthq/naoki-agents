package run

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "shell_run"

const (
	defaultTimeoutSeconds = 60
	maxTimeoutSeconds     = 300
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Run a short foreground shell command inside a workspace (build, mkdir, tests). " +
			"Returns exit status, elapsed time, and compact plain-text stdout/stderr; a timeout explicitly says it killed the command. Default timeout 60s, hard cap 300s. " +
			"Do NOT use for long-lived processes (npm run dev, next dev, vite, servers, watchers) — " +
			"those must use shell_process_start / shell_process_list / shell_process_logs / shell_process_stop.",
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
