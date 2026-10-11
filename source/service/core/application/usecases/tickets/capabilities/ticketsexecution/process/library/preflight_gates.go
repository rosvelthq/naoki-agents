package library

import (
	"fmt"

	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticketexecution"
)

// LinkDefaultBranch returns the link branch or "main" when empty.
func LinkDefaultBranch(branch string) string {
	if branch == "" {
		return "main"
	}
	return branch
}

// GateMissingRepoImage returns a gate when no succeeded image build exists
// or smoke has not yet satisfied readiness.
func GateMissingRepoImage(build *repoimagebuild.Build, repoFullName string) *GateFailure {
	if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
		return &GateFailure{
			Reason: ticketexecution.StoppedReasonNoRepoImage,
			Note:   fmt.Sprintf("no succeeded repo image build for %s", repoFullName),
		}
	}
	if !repoimagebuild.SmokeSatisfiesReadiness(build.SmokeStatus, build.SmokeSkipReason) {
		return &GateFailure{
			Reason: ticketexecution.StoppedReasonNoRepoImage,
			Note:   fmt.Sprintf("repo image smoke not ready for %s (smoke=%s)", repoFullName, build.SmokeStatus),
		}
	}
	return nil
}

// GateAwaitingConfiguration returns a gate when runtime env is incomplete.
func GateAwaitingConfiguration(envRes *resolveenv.ResolvedRuntime, repoFullName string) *GateFailure {
	if envRes == nil {
		return nil
	}
	if len(envRes.UnresolvedRefs) == 0 && len(envRes.UnboundEnvVars) == 0 {
		return nil
	}
	return &GateFailure{
		Reason: ticketexecution.StoppedReasonSetupFailed,
		Note: fmt.Sprintf("awaiting_configuration for %s: missing_secrets=%v unbound_envs=%v",
			repoFullName, envRes.UnresolvedRefs, envRes.UnboundEnvVars),
	}
}

// GateSetupFailed builds a setup-failed gate with a formatted note.
func GateSetupFailed(repoFullName, action string, err error) *GateFailure {
	return &GateFailure{
		Reason: ticketexecution.StoppedReasonSetupFailed,
		Note:   fmt.Sprintf("%s for %s: %v", action, repoFullName, err),
	}
}

// GateBlockedDependency returns a gate when dependency analysis auto-blocked the ticket.
func GateBlockedDependency(blockerTicketID, reason string) *GateFailure {
	note := reason
	if blockerTicketID != "" {
		note = fmt.Sprintf("blocked by ticket %s: %s", blockerTicketID, reason)
	}
	return &GateFailure{
		Reason: ticketexecution.StoppedReasonBlockedDependency,
		Note:   note,
	}
}

// GateInteractivePipeline returns a gate when a pipeline job targets an interactive session ticket.
func GateInteractivePipeline(ticketID string) *GateFailure {
	return &GateFailure{
		Reason: ticketexecution.StoppedReasonSetupFailed,
		Note:   fmt.Sprintf("interactive session ticket %s cannot run pipeline execution", ticketID),
	}
}
