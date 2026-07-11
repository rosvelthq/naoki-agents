package processstart

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "shell_process_start"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Start a long-lived command in the background (dev servers, watchers). " +
			"Returns a process id, status after a short settle, log tails, and current listeners. " +
			"Use this instead of shell_run for anything that does not exit (npm run dev, next dev, vite, etc.).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"command":   {Type: definition.SchemaString, Description: "Shell command to run (e.g. npm run dev -- --hostname 0.0.0.0 -p 8080)."},
				"cwd":       {Type: definition.SchemaString, Description: "Working directory inside the environment (default /workspace)."},
				"name":      {Type: definition.SchemaString, Description: "Optional short label for shell_process_list."},
			},
			Required:             []string{"workspace", "command"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
