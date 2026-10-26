package preflightgate

import (
	"fmt"

	"naokiagents/service/core/application/interfaces"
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

// MissingRepoImage returns a gate when no succeeded image build exists.
func MissingRepoImage(build *repoimagebuild.Build, repoFullName string) *interfaces.PreflightFailure {
	if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
		return &interfaces.PreflightFailure{
			Reason: ticketexecution.StoppedReasonNoRepoImage,
			Note:   fmt.Sprintf("no succeeded repo image build for %s", repoFullName),
		}
	}
	return nil
}

// AwaitingConfiguration returns a gate when runtime env is incomplete.
func AwaitingConfiguration(envRes *interfaces.ResolvedRuntime, repoFullName string) *interfaces.PreflightFailure {
	if envRes == nil {
		return nil
	}
	if len(envRes.UnresolvedRefs) == 0 && len(envRes.UnboundEnvVars) == 0 {
		return nil
	}
	return &interfaces.PreflightFailure{
		Reason: ticketexecution.StoppedReasonSetupFailed,
		Note: fmt.Sprintf("awaiting_configuration for %s: missing_secrets=%v unbound_envs=%v",
			repoFullName, envRes.UnresolvedRefs, envRes.UnboundEnvVars),
	}
}

// SetupFailed builds a setup-failed gate with a formatted note.
func SetupFailed(repoFullName, action string, err error) *interfaces.PreflightFailure {
	return &interfaces.PreflightFailure{
		Reason: ticketexecution.StoppedReasonSetupFailed,
		Note:   fmt.Sprintf("%s for %s: %v", action, repoFullName, err),
	}
}

// BlockedDependency returns a gate when dependency analysis auto-blocked the ticket.
func BlockedDependency(blockerTicketID, reason string) *interfaces.PreflightFailure {
	note := reason
	if blockerTicketID != "" {
		note = fmt.Sprintf("blocked by ticket %s: %s", blockerTicketID, reason)
	}
	return &interfaces.PreflightFailure{
		Reason: ticketexecution.StoppedReasonBlockedDependency,
		Note:   note,
	}
}

// InteractivePipeline returns a gate when a pipeline job targets an interactive session ticket.
func InteractivePipeline(ticketID string) *interfaces.PreflightFailure {
	return &interfaces.PreflightFailure{
		Reason: ticketexecution.StoppedReasonSetupFailed,
		Note:   fmt.Sprintf("interactive session ticket %s cannot run pipeline execution", ticketID),
	}
}
