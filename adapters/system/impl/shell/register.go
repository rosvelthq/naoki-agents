package shell

import (
	"codara/core/domain"
	"codara/core/ports"
)

// RegisterShell registers bash, background_exec, read_output, and kill_process with the registry.
func RegisterShell(r ports.ToolRegistry) {
	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "bash",
			Category:    "shell",
			Description: "Execute a shell command and return combined stdout+stderr. Use for builds, tests, one-off commands. Has timeout; use background_exec for long-running processes.",
			Parameters: []domain.ParamSpec{
				{Name: "command", Type: "string", Description: "Shell command to run.", Required: true},
				{Name: "working_dir", Type: "string", Description: "Directory to run in (default: cwd)."},
				{Name: "timeout_ms", Type: "integer", Description: "Max execution time in ms (default: 30000)."},
			},
		},
		Execute: bash,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "background_exec",
			Category:    "shell",
			Description: "Start a long-running process in the background (dev servers, watchers). Returns PID for read_output and kill_process. Output is capped to avoid memory use.",
			Parameters: []domain.ParamSpec{
				{Name: "command", Type: "string", Description: "Shell command to run.", Required: true},
				{Name: "working_dir", Type: "string", Description: "Directory to run in (default: cwd)."},
			},
		},
		Execute: backgroundExec,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "read_output",
			Category:    "shell",
			Description: "Read accumulated stdout/stderr from a background process started with background_exec.",
			Parameters: []domain.ParamSpec{
				{Name: "pid", Type: "integer", Description: "Process ID from background_exec.", Required: true},
			},
		},
		Execute: readOutput,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "kill_process",
			Category:    "shell",
			Description: "Send SIGKILL to a tracked background process.",
			Parameters: []domain.ParamSpec{
				{Name: "pid", Type: "integer", Description: "Process ID to kill.", Required: true},
			},
		},
		Execute: killProcess,
	})
}
