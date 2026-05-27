package process

import (
	"naokiagents/service/core/application/interfaces"
)

// Command is decoded from job.Payload by the driving adapter (reuses the
// evaluation Payload shape — Tickets[0] is the target, SummaryRef points
// at the originating ticket_evaluations row).
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is stored on the ticket_executions row and used as a sandbox label.
	JobID string

	// TicketID identifies the ticket whose plan this attempt
	// implements.
	TicketID string

	// EvaluationRef is the ticket_evaluations.id of the
	// MEDIUM_OR_LOWER verdict that enqueued this job. Optional: when
	// nil the loop runs without the prior summary in its system
	// prompt (the v1 ticket title + description still anchor it).
	EvaluationRef *string
}
