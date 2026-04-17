// Package push holds the "refresh embedded token then push branch" use case.
// The refresh is mandatory: installation tokens expire after ≤1h and a task
// that took long enough to start pushing with a stale URL would fail.
package push

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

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
	if cmd.InstallationID == "" || cmd.Owner == "" || cmd.Repo == "" || cmd.Branch == "" {
		return Response{}, fmt.Errorf("installation, owner, repo and branch are required")
	}
	if err := workspacepath.ValidateUnderRoot(u.root, cmd.WorkspacePath); err != nil {
		return Response{}, err
	}
	provider, err := u.registry.ForInstallation(ctx, cmd.InstallationID)
	if err != nil {
		return Response{}, fmt.Errorf("for installation: %w", err)
	}
	cloneURL, err := provider.InstallationCloneURL(ctx, cmd.Owner, cmd.Repo)
	if err != nil {
		return Response{}, fmt.Errorf("installation clone url: %w", err)
	}
	if err := u.git.SetRemoteURL(ctx, cmd.WorkspacePath, cloneURL); err != nil {
		return Response{}, err
	}
	if err := u.git.Push(ctx, cmd.WorkspacePath, cmd.Branch); err != nil {
		return Response{}, err
	}
	return Response{}, nil
}
