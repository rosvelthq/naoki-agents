package git

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports/output"
)

type logArgs struct {
	Count    int    `json:"count,omitempty"`
	Oneline  bool   `json:"oneline,omitempty"`
	Ref      string `json:"ref,omitempty"`
	FilePath string `json:"file_path,omitempty"`
}

func LogDefinition() tool.Tool {
	return tool.Tool{
		Name:        "git_log",
		Description: "Show commit history.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"count":     {"type": "integer", "description": "Number of commits (default: 10)"},
				"oneline":   {"type": "boolean", "description": "One-line format"},
				"ref":       {"type": "string", "description": "Branch or commit ref"},
				"file_path": {"type": "string", "description": "Limit to specific file"}
			}
		}`)),
		ReadOnly: true,
	}
}

func NewLogHandler(root string, runner output.CommandRunner) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args logArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", err
		}

		count := args.Count
		if count <= 0 {
			count = 10
		}

		gitArgs := []string{"log", fmt.Sprintf("-n%d", count)}
		if args.Oneline {
			gitArgs = append(gitArgs, "--oneline")
		}
		if args.Ref != "" {
			gitArgs = append(gitArgs, args.Ref)
		}
		if args.FilePath != "" {
			gitArgs = append(gitArgs, "--", args.FilePath)
		}

		return RunGit(ctx, runner, root, gitArgs...)
	}
}
