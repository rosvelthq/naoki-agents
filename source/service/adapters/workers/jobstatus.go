package workers

import (
	"fmt"

	"naokiagents/service/core/application/usecases/tickets/execution/library/joboutcome"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// FromExecutionAttempt delegates to application-layer joboutcome rules (L-EXEC-04).
func FromExecutionAttempt(
	att ticketexecution.Attempt,
	outcomes []ticketexecution.WorkspaceOutcome,
	purpose ticket.Purpose,
	finalMessage string,
	applyErr, pubErr error,
) (job.LogStatus, string) {
	return joboutcome.FromAttempt(att, outcomes, purpose, finalMessage, applyErr, pubErr)
}

// FromEvaluationErrors maps evaluation apply/publish errors onto a job log status.
func FromEvaluationErrors(applyErr, pubErr error) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	if pubErr != nil {
		if output.IsProviderError(pubErr) {
			return job.LogStatusUnworkable, fmt.Sprintf("publish: provider: %v", pubErr)
		}
		return job.LogStatusFailed, fmt.Sprintf("publish: %v", pubErr)
	}
	return job.LogStatusSucceeded, ""
}
