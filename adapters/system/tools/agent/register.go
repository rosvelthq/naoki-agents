package agent

import "codara/core/lib/tools"

// RegisterAgent adds the done tool to the sink.
func RegisterAgent(sink tools.Sink) {
	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "done",
			Category:    "agent",
			Description: "Signal that the task is complete. Include a summary and optionally list files modified and commands run.",
			Parameters: []tools.Param{
				{Name: "summary", Type: "string", Description: "What was accomplished and any follow-up notes.", Required: true},
				{Name: "files_modified", Type: "string", Description: "Newline-separated list of files created, modified, or deleted (optional).", Required: false},
				{Name: "commands_run", Type: "string", Description: "Newline-separated list of significant commands executed (optional).", Required: false},
			},
		},
		Execute: done,
	})
}
