package createfrombacklog

import "naokiagents/service/core/application/interfaces"

// Response holds the result of creating a project from a backlog.
type Response struct {
	interfaces.UseCaseBaseResponse
	ProjectID      string
	ProjectName    string
	TrackerID      string
	TicketsCreated int
}
