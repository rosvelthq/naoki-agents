package git

import (
	"context"
	"encoding/json"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports/output"
)

type checkoutArgs struct {
	Branch string `json:"branch"`
	Create bool   `json:"create,omitempty"`
}

func CheckoutDefinition() tool.Tool {
	return tool.Tool{
		Name:        "git_checkout",
		Description: "Switch branches or create a new branch.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"branch": {"type": "string", "description": "Branch name"},
				"create": {"type": "boolean", "description": "Create new branch"}
			},
			"required": ["branch"]
		}`)),
	}
}

func NewCheckoutHandler(root string, runner output.CommandRunner) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args checkoutArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", err
		}

		gitArgs := []string{"checkout"}
		if args.Create {
			gitArgs = append(gitArgs, "-b")
		}
		gitArgs = append(gitArgs, args.Branch)

		return RunGit(ctx, runner, root, gitArgs...)
	}
}
