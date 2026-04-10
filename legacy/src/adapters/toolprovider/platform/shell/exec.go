package shell

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports/output"
)

type execArgs struct {
	Command string `json:"command"`
}

func ExecDefinition() tool.Tool {
	return tool.Tool{
		Name:        "shell_exec",
		Description: "Execute a shell command and return its output.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"command": {"type": "string", "description": "Shell command to execute"}
			},
			"required": ["command"]
		}`)),
	}
}

func NewExecHandler(root string, runner output.CommandRunner) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args execArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		out, err := runner.Run(ctx, root, "sh", "-c", args.Command)
		if err != nil {
			return "", fmt.Errorf("shell exec: %w", err)
		}
		return out, nil
	}
}
