package git

import (
	"context"
	"encoding/json"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports/output"
)

type branchArgs struct {
	All bool `json:"all,omitempty"`
}

func BranchDefinition() tool.Tool {
	return tool.Tool{
		Name:        "git_branch",
		Description: "List branches.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"all": {"type": "boolean", "description": "Include remote branches"}
			}
		}`)),
		ReadOnly: true,
	}
}

func NewBranchHandler(root string, runner output.CommandRunner) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args branchArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", err
		}

		gitArgs := []string{"branch"}
		if args.All {
			gitArgs = append(gitArgs, "--all")
		}

		return RunGit(ctx, runner, root, gitArgs...)
	}
}
