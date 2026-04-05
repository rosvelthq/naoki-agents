package git

import (
	"context"
	"encoding/json"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports/output"
)

type diffArgs struct {
	Staged   bool   `json:"staged,omitempty"`
	Ref      string `json:"ref,omitempty"`
	FilePath string `json:"file_path,omitempty"`
}

func DiffDefinition() tool.Tool {
	return tool.Tool{
		Name:        "git_diff",
		Description: "Show changes in the working tree or between commits.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"staged":    {"type": "boolean", "description": "Show staged changes"},
				"ref":       {"type": "string", "description": "Compare against ref (commit/branch)"},
				"file_path": {"type": "string", "description": "Limit diff to a specific file"}
			}
		}`)),
		ReadOnly: true,
	}
}

func NewDiffHandler(root string, runner output.CommandRunner) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args diffArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", err
		}

		gitArgs := []string{"diff"}
		if args.Staged {
			gitArgs = append(gitArgs, "--cached")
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
