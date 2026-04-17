// Package prepare holds the "start a new task workspace" use case: resolve
// a fresh installation token, shallow-clone the base branch, and create the
// task branch on top. The caller is responsible for eventually invoking the
// cleanup use case so the on-disk token doesn't outlive the task.
package prepare

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	"os"

	"naokiagents/service/core/application/usecases/integrations/github/agentworkspace/workspacepath"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	registry output.VCSProviderRegistry
	git      output.GitWorkspace
	root     string
}

func NewUseCase(registry output.VCSProviderRegistry, git output.GitWorkspace, root string) *UseCase {
	return &UseCase{registry: registry, git: git, root: root}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.InstallationID == "" || cmd.Owner == "" || cmd.Repo == "" ||
		cmd.BaseBranch == "" || cmd.NewBranch == "" {
		return Response{}, fmt.Errorf("installation, owner, repo, base branch and new branch are required")
	}
	path, err := workspacepath.Resolve(u.root, cmd.TaskID)
	if err != nil {
		return Response{}, err
	}
	// Refuse to reuse a stale directory — a prior run may have left behind
	// secrets in .git/config. The caller should have called cleanup first.
	if _, err := os.Stat(path); err == nil {
		return Response{}, fmt.Errorf("workspace %q already exists", path)
	}
	if err := os.MkdirAll(u.root, 0o700); err != nil {
		return Response{}, fmt.Errorf("create workspace root: %w", err)
	}

	provider, err := u.registry.ForInstallation(ctx, cmd.InstallationID)
	if err != nil {
		return Response{}, fmt.Errorf("for installation: %w", err)
	}
	cloneURL, err := provider.InstallationCloneURL(ctx, cmd.Owner, cmd.Repo)
	if err != nil {
		return Response{}, fmt.Errorf("installation clone url: %w", err)
	}
	if err := u.git.Clone(ctx, cloneURL, cmd.BaseBranch, path); err != nil {
		return Response{}, err
	}
	if err := u.git.Checkout(ctx, path, cmd.NewBranch); err != nil {
		return Response{}, err
	}
	return Response{WorkspacePath: path}, nil
}
