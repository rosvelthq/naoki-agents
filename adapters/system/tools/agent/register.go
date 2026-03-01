package agent

import "codara/core/lib/tools"

// RegisterAgent adds the done tool to the sink.
func RegisterAgent(sink tools.Sink) {
	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "done",
			Category:    "agent",
			Description: "Signal that the task is complete. Include a brief summary of what was accomplished.",
			Parameters: []tools.Param{
				{Name: "summary", Type: "string", Description: "What was done and any follow-up notes.", Required: true},
			},
		},
		Execute: done,
	})
}
