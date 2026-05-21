package helpers

import (
	"context"

	"naokiagents/service/core/application/usecases/workspace/commit_volatile_naokifile"
	agentinternal "naokiagents/service/core/application/usecases/workspace/naokifileagent/helpers/internal"
	"naokiagents/service/core/ports/output"
)

type LoopState = agentinternal.LoopState

func NewLoopState(
	repoID string,
	log output.Logger,
	initialVolatile []byte,
	maxDoneFailures int,
	commit *commit_volatile_naokifile.UseCase,
) *LoopState {
	return agentinternal.NewLoopState(repoID, log, initialVolatile, maxDoneFailures, commit)
}

func BuildSystemPrompt(repoKey, branch string, volatile []byte, workspace string) string {
	return agentinternal.BuildSystemPrompt(repoKey, branch, volatile, workspace)
}

func SplitRepoFullName(full string) (owner, name string, err error) {
	return agentinternal.SplitRepoFullName(full)
}

func EnsureGit(ctx context.Context, rt output.ContainerRuntime, cID string) error {
	return agentinternal.EnsureGit(ctx, rt, cID)
}
