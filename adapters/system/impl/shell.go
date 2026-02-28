package impl

import (
	"os/exec"
	"strings"

	"codara/core/domain"
	"codara/core/ports"
)

// RegisterShell registers run_command with the registry.
func RegisterShell(r ports.ToolRegistry) {
	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "run_command",
			Category:    "terminal",
			Description: "Run a shell command and return combined stdout/stderr.",
			Parameters: []domain.ParamSpec{
				{Name: "command", Type: "string", Description: "Command line to execute (split on whitespace).", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) domain.ToolResult {
			command := domain.PStr(p, "command")
			parts := strings.Fields(command)
			if len(parts) == 0 {
				return domain.Fail("run_command", "empty command")
			}
			cmd := exec.Command(parts[0], parts[1:]...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				return domain.Fail("run_command", "command failed: %v\noutput:\n%s", err, string(out))
			}
			return domain.Ok("run_command", "%s", string(out))
		},
	})
}
