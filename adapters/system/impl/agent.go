package impl

import (
	"codara/core/domain"
	"codara/core/ports"
)

// RegisterAgent registers the done tool with the registry.
func RegisterAgent(r ports.ToolRegistry) {
	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "done",
			Category:    "agent",
			Description: "Signal that the task is complete. Include a brief summary of what was accomplished.",
			Parameters: []domain.ParamSpec{
				{Name: "summary", Type: "string", Description: "What was done and any follow-up notes.", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) domain.ToolResult {
			return domain.Ok("done", "%s", domain.PStr(p, "summary"))
		},
	})
}
