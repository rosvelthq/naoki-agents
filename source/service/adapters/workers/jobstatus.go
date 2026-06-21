package workers

import (
	codereviewjoboutcome "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/joboutcome"
	decompjoboutcome "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library/joboutcome"
	evaljoboutcome "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library/joboutcome"
	"naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library/joboutcome"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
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

// FromEvaluationErrors delegates to application-layer joboutcome rules.
func FromEvaluationErrors(applyErr error) (job.LogStatus, string) {
	return evaljoboutcome.FromApply(applyErr)
}

// FromDecompositionApply delegates to application-layer joboutcome rules.
func FromDecompositionApply(applyErr error, fallbackExecution bool) (job.LogStatus, string) {
	return decompjoboutcome.FromApply(applyErr, fallbackExecution)
}

// FromCodeReviewErrors delegates to application-layer joboutcome rules.
func FromCodeReviewErrors(applyErr, pubErr, finErr error, mergeAttempted bool, mergeErr error) (job.LogStatus, string) {
	return codereviewjoboutcome.FromApplyPublish(applyErr, pubErr, finErr, mergeAttempted, mergeErr)
}
