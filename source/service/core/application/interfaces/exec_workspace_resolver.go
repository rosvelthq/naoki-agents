package interfaces

import (
	"context"

	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
)

type ResolveExecWorkspaceInput struct {
	ProjectID       string
	Link            vcs.RepositoryLink
	Repo            vcs.Repository
	TicketID        string
	ValueTarget     variable.ValueTarget
	PerJobOverrides map[string]string
}

type ExecWorkspaceResolver interface {
	// Resolve returns a gate (not an error) for user-fixable setup problems.
	Resolve(ctx context.Context, in ResolveExecWorkspaceInput) (ExecWorkspace, *PreflightFailure, error)
}
