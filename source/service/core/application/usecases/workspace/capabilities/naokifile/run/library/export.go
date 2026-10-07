package helpers

import (
	"context"

	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/commit"
	agentinternal "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/internal"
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
	commit *commit.UseCase,
) *LoopState {
	return agentinternal.NewLoopState(repoID, repoShortName, log, initialVolatile, maxSetFailures, commit)
}

// PriorFailureSection tells the agent why the existing NAOKIFILE failed; empty when none.
func PriorFailureSection(failure string) string {
	return agentinternal.PriorFailureSection(failure)
}

func BuildSystemPrompt(repoKey, branch, repoShortName string, volatile []byte, workspace string) string {
	return agentinternal.BuildSystemPrompt(repoKey, branch, repoShortName, volatile, workspace)
}

// BuildProfilePrompt is the system prompt of the read-only profile run.
func BuildProfilePrompt(repoKey, branch, workspace string, maxRounds int) string {
	return agentinternal.BuildProfilePrompt(repoKey, branch, workspace, maxRounds)
}

func SplitRepoFullName(full string) (owner, name string, err error) {
	return agentinternal.SplitRepoFullName(full)
}

func EnsureGit(ctx context.Context, env unit.Executor) error {
	return agentinternal.EnsureGit(ctx, env)
}
