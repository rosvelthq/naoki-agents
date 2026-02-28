package tools

import (
	"os/exec"
	"strings"

	"codara/core"
)

// RegisterShell registers run_command with the registry.
func RegisterShell(r core.ToolRegistry) {
	r.Register(core.Tool{
		Spec: core.ToolSpec{
			Name:        "run_command",
			Category:    "terminal",
			Description: "Run a shell command and return combined stdout/stderr.",
			Parameters: []core.ParamSpec{
				{Name: "command", Type: "string", Description: "Command line to execute (split on whitespace).", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) core.ToolResult {
			command := core.PStr(p, "command")
			parts := strings.Fields(command)
			if len(parts) == 0 {
				return core.Fail("run_command", "empty command")
			}
			cmd := exec.Command(parts[0], parts[1:]...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				return core.Fail("run_command", "command failed: %v\noutput:\n%s", err, string(out))
			}
			return core.Ok("run_command", "%s", string(out))
		},
	})
}
