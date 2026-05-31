package process

import "naokiagents/service/core/application/interfaces"

// Command is decoded from job.Payload by the driving adapter.
type Command struct {
	interfaces.UseCaseBaseCommand
	JobID          string
	InstallationID string
	RepoFullName   string
	PRNumber       int
	TicketID       string
	AttemptID      string
}
