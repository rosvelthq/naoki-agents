package workers

import (
	codereviewjoboutcome "naokiagents/service/core/application/usecases/tickets/codereview/library/joboutcome"
	decompjoboutcome "naokiagents/service/core/application/usecases/tickets/decomposition/library/joboutcome"
	evaljoboutcome "naokiagents/service/core/application/usecases/tickets/evaluation/library/joboutcome"
	"naokiagents/service/core/application/usecases/tickets/execution/library/joboutcome"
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
func FromEvaluationErrors(applyErr, pubErr error) (job.LogStatus, string) {
	return evaljoboutcome.FromApplyPublish(applyErr, pubErr)
}

// FromDecompositionApply delegates to application-layer joboutcome rules.
func FromDecompositionApply(applyErr error, depthExceeded bool) (job.LogStatus, string) {
	return decompjoboutcome.FromApply(applyErr, depthExceeded)
}

// FromCodeReviewErrors delegates to application-layer joboutcome rules.
func FromCodeReviewErrors(applyErr, pubErr error) (job.LogStatus, string) {
	return codereviewjoboutcome.FromApplyPublish(applyErr, pubErr)
}
