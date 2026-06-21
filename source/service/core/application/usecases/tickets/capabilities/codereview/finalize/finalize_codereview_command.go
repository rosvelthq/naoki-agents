package finalize

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/codereview"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID          string
	TicketID       string
	AttemptID      string
	Verdict        codereview.Verdict
	MergeAttempted bool
	MergeErr       error
	RepoKey        string
	PRNumber       int
}
