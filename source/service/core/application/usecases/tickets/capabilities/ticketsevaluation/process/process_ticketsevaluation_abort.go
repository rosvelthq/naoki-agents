package process

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
)

// ClearEvaluatingOnFailure drops EVALUATING when the job will not retry or when
// apply fails. Retries keep the tag so the UI reflects an in-flight evaluation.
// Clearing uses Agentic("") so Move does not auto-QUEUED; the ticket repository
// persists empty agentic as SQL NULL (CHECK requires NULL, not "").
func (u *UseCase) ClearEvaluatingOnFailure(
	ctx context.Context,
	ticketID string,
	attempt, maxAttempts int,
	err error,
) {
	if u.ticketMove == nil || ticketID == "" {
		return
	}
	if err != nil && interfaces.IsWorkerCrashClass(err) && attempt < maxAttempts {
		return
	}
	cleared := ticket.Agentic("")
	_, _ = u.ticketMove.Move(ctx, ticketID, ticket.MoveCommand{
		Status:    ticket.StatusToDo,
		Substatus: string(ticket.StatusToDo),
		Agentic:   &cleared,
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindEvaluation)},
		Reason:    "evaluation job failed",
	})
}
