package process

import "naokiagents/service/core/application/interfaces"

// Command is decoded from job.Payload by the driving adapter so the
// use case never depends on the queue row shape.
type Command struct {
	interfaces.UseCaseBaseCommand
	JobID     string
	TicketIDs []string
}
