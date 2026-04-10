package git

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports/output"
)

type commitArgs struct {
	Message   string   `json:"message"`
	FilePaths []string `json:"file_paths,omitempty"`
}

func CommitDefinition() tool.Tool {
	return tool.Tool{
		Name:        "git_commit",
		Description: "Stage files and create a commit.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"message":    {"type": "string", "description": "Commit message"},
				"file_paths": {"type": "array", "items": {"type": "string"}, "description": "Files to stage (default: all)"}
			},
			"required": ["message"]
		}`)),
	}
}

func NewCommitHandler(root string, runner output.CommandRunner) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args commitArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", err
		}

		if len(args.FilePaths) > 0 {
			addArgs := append([]string{"add"}, args.FilePaths...)
			if _, err := RunGit(ctx, runner, root, addArgs...); err != nil {
				return "", fmt.Errorf("staging files: %w", err)
			}
		} else {
			if _, err := RunGit(ctx, runner, root, "add", "-A"); err != nil {
				return "", fmt.Errorf("staging all: %w", err)
			}
		}

		out, err := RunGit(ctx, runner, root, "commit", "-m", args.Message)
		if err != nil {
			return "", fmt.Errorf("commit: %w", err)
		}
		return out, nil
	}
}
