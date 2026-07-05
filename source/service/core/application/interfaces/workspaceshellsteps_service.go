package interfaces

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// WorkspaceShellStepsService runs sequential POSIX shell steps inside a runtime environment.
type WorkspaceShellStepsService interface {
	Execute(ctx context.Context, req WorkspaceShellStepsRequest) (WorkspaceShellStepsResult, error)
}

// WorkspaceShellStepsRequest is input for running a naokifile script in a container workspace.
type WorkspaceShellStepsRequest struct {
	Environment  output.Environment
	WorkingDir   string
	Script       naokifile.Script
	EnvValues    map[string]string
	SecretValues map[string]string
}

// WorkspaceShellStepsResult reports the terminal step outcome.
type WorkspaceShellStepsResult struct {
	ExitCode   int
	LastStderr string
}
