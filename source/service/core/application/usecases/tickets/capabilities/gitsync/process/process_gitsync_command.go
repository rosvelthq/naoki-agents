package process

import "naokiagents/service/core/application/interfaces"

// Command identifies the ticket (and optional env) to sync.
type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID       string
	EnvironmentID  string
	BaseBranch     string // optional override; default from vcs link
	HeadBranch     string // optional override; default exec branch
	OrganizationID string
	ProjectID      string
	JobID          string // for LLM usage attribution (Phase C)
}
