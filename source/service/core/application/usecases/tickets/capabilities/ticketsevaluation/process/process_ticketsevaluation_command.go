package process

import "naokiagents/service/core/application/interfaces"

// Command is decoded from job.Payload by the driving adapter so the
// use case never depends on the queue row shape.
type Command struct {
	interfaces.UseCaseBaseCommand
	JobID     string
	// JobLogID is the orc_job_logs.id for this claim/attempt (SYSTEM transcript marker).
	JobLogID  string
	TicketIDs []string
}
