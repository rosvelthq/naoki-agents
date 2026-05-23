package process

import (
	"naokiagents/service/core/application/interfaces"
	evalhelpers "naokiagents/service/core/application/usecases/tickets/evaluation/process/helpers"
)

// Command is decoded from job.Payload by the driving adapter so the
// use case never depends on the queue row shape.
type Command struct {
	interfaces.UseCaseBaseCommand
	// JobID is used as the workspace dir name and as a label on every
	// sandbox environment.
	JobID string
	// TicketIDs is the decoded payload.Tickets slice.
	TicketIDs []string
}

// Payload is the JSON shape written into job.Job.Payload for EVALUATION jobs.
type Payload = evalhelpers.Payload

// DecodePayload parses raw bytes from job.Job.Payload and validates it.
func DecodePayload(raw []byte) (Payload, error) {
	return evalhelpers.DecodePayload(raw)
}
