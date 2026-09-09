package process

import (
	"naokiagents/service/core/application/interfaces"
)

// Command is decoded from job.Payload by the driving adapter.
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID labels sandbox environments for this run.
	JobID string

	// JobLogID is the orc_job_logs.id for this claim/attempt (SYSTEM transcript marker).
	JobLogID string

	// TicketID identifies the ticket whose plan this attempt implements.
	TicketID string

	// EvaluationRef is the tkt_events.id (Kind=EVALUATED) that enqueued
	// this job. Optional — when nil the loop runs without the prior
	// evaluation summary in its system prompt.
	EvaluationRef *string
}
