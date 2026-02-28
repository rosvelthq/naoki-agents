package tools

import (
	"codara/core"
)

// RegisterAgent registers the done tool with the registry.
func RegisterAgent(r core.ToolRegistry) {
	r.Register(core.Tool{
		Spec: core.ToolSpec{
			Name:        "done",
			Category:    "agent",
			Description: "Signal that the task is complete. Include a brief summary of what was accomplished.",
			Parameters: []core.ParamSpec{
				{Name: "summary", Type: "string", Description: "What was done and any follow-up notes.", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) core.ToolResult {
			return core.Ok("done", "%s", core.PStr(p, "summary"))
		},
	})
}
