package git

import (
	"context"
	"fmt"
)

// CommandRunner abstracts shell command execution for testability.
type CommandRunner interface {
	Run(ctx context.Context, dir string, name string, args ...string) (stdout string, err error)
}

// RunGit executes a git command in the given workspace directory.
func RunGit(ctx context.Context, runner CommandRunner, root string, args ...string) (string, error) {
	out, err := runner.Run(ctx, root, "git", args...)
	if err != nil {
		return "", fmt.Errorf("git %v: %w", args, err)
	}
	return out, nil
}
