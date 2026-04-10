package git

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports/output"
)

func StatusDefinition() tool.Tool {
	return tool.Tool{
		Name:        "git_status",
		Description: "Show working tree status (short format with branch info).",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {}
		}`)),
		ReadOnly: true,
	}
}

func NewStatusHandler(root string, runner output.CommandRunner) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		out, err := RunGit(ctx, runner, root, "status", "--short", "--branch")
		if err != nil {
			return "", fmt.Errorf("git status: %w", err)
		}
		return out, nil
	}
}
