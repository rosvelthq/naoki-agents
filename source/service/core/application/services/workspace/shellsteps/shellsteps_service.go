package shellsteps

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	wsshellsteps "naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
)

type ShellStepsService struct {
	runner *wsshellsteps.UseCase
}

var _ interfaces.WorkspaceShellStepsService = (*ShellStepsService)(nil)

func NewService() interfaces.WorkspaceShellStepsService {
	return &ShellStepsService{runner: wsshellsteps.NewUseCase()}
}

func (s *ShellStepsService) Execute(ctx context.Context, req interfaces.WorkspaceShellStepsRequest) (interfaces.WorkspaceShellStepsResult, error) {
	resp, err := s.runner.Execute(ctx, wsshellsteps.Command{
		Environment:  req.Environment,
		WorkingDir:   req.WorkingDir,
		Script:       req.Script,
		EnvValues:    req.EnvValues,
		SecretValues: req.SecretValues,
	})
	if err != nil {
		return interfaces.WorkspaceShellStepsResult{}, err
	}
	return interfaces.WorkspaceShellStepsResult{
		ExitCode:   resp.ExitCode,
		LastStderr: resp.LastStderr,
	}, nil
}
