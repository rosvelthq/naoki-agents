// Package cleanup removes a task workspace from disk. `.git/config` inside
// the clone contains the installation token embedded in the remote URL, so
// this should run in a defer path regardless of task outcome.
package cleanup

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	"os"

	"naokiagents/service/core/application/usecases/integrations/github/agentworkspace/workspacepath"
)

type UseCase struct {
	root string
}

func NewUseCase(root string) *UseCase {
	return &UseCase{root: root}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(_ context.Context, cmd Command) (Response, error) {
	if err := workspacepath.ValidateUnderRoot(u.root, cmd.WorkspacePath); err != nil {
		return Response{}, err
	}
	if err := os.RemoveAll(cmd.WorkspacePath); err != nil {
		return Response{}, fmt.Errorf("remove workspace: %w", err)
	}
	return Response{}, nil
}
