package helpers

import (
	"context"

	"naokiagents/service/core/application/usecases/workspace/commit_volatile_naokifile"
	agentinternal "naokiagents/service/core/application/usecases/workspace/naokifileagent/helpers/internal"
	"naokiagents/service/core/ports/output"
)

// ErrRepositoryInaccessible marks permanent repository-access failures.
var ErrRepositoryInaccessible = agentinternal.ErrRepositoryInaccessible

// IsUnworkable reports whether err is a permanent repository-access failure.
func IsUnworkable(err error) bool {
	return agentinternal.IsUnworkable(err)
}

type LoopState = agentinternal.LoopState

func NewLoopState(
	repoID, repoShortName string,
	log output.Logger,
	initialVolatile []byte,
	maxSetFailures int,
	commit *commit_volatile_naokifile.UseCase,
) *LoopState {
	return agentinternal.NewLoopState(repoID, repoShortName, log, initialVolatile, maxSetFailures, commit)
}

func BuildSystemPrompt(repoKey, branch, repoShortName string, volatile []byte, workspace string) string {
	return agentinternal.BuildSystemPrompt(repoKey, branch, repoShortName, volatile, workspace)
}

func SplitRepoFullName(full string) (owner, name string, err error) {
	return agentinternal.SplitRepoFullName(full)
}

func EnsureGit(ctx context.Context, env output.Environment) error {
	return agentinternal.EnsureGit(ctx, env)
}
