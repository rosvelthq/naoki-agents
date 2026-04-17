// Package commit holds the "stage-all and commit as naoki[bot]" use case.
// Returns ErrNothingToCommit when the working tree is clean so callers can
// distinguish a no-op from a real failure without parsing git output.
package commit

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/application/usecases/integrations/github/agentworkspace/workspacepath"
	"naokiagents/service/core/ports/output"
)

// ErrNothingToCommit is returned when `git status --porcelain` is empty
// after staging. It is expected during long-running tasks whose last step
// produced no file changes.
var ErrNothingToCommit = errors.New("no changes to commit")

type UseCase struct {
	git  output.GitWorkspace
	root string
}

func NewUseCase(git output.GitWorkspace, root string) *UseCase {
	return &UseCase{git: git, root: root}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Message == "" {
		return Response{}, fmt.Errorf("commit message is required")
	}
	if err := workspacepath.ValidateUnderRoot(u.root, cmd.WorkspacePath); err != nil {
		return Response{}, err
	}
	if err := u.git.StageAll(ctx, cmd.WorkspacePath); err != nil {
		return Response{}, err
	}
	changed, err := u.git.HasChanges(ctx, cmd.WorkspacePath)
	if err != nil {
		return Response{}, err
	}
	if !changed {
		return Response{}, ErrNothingToCommit
	}
	sha, err := u.git.Commit(ctx, cmd.WorkspacePath, cmd.Message)
	if err != nil {
		return Response{}, err
	}
	return Response{SHA: sha}, nil
}
