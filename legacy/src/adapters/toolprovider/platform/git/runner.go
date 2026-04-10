package git

import (
	"context"
	"fmt"

	"naokiagents/core/ports/output"
)

// RunGit executes a git command in the given workspace directory.
func RunGit(ctx context.Context, runner output.CommandRunner, root string, args ...string) (string, error) {
	out, err := runner.Run(ctx, root, "git", args...)
	if err != nil {
		return "", fmt.Errorf("git %v: %w", args, err)
	}
	return out, nil
}
