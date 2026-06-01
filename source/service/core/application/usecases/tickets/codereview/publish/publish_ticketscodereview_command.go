package publish

import (
	"naokiagents/service/core/application/interfaces"
	codereviewlib "naokiagents/service/core/application/usecases/tickets/codereview/library"
	"naokiagents/service/core/domain/codereview"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID            string
	TicketID         string
	AttemptID        string
	PRNumber         int
	RepoKey          string
	InstallationID   string
	Verdict          codereview.Verdict
	Score            int
	Review           codereviewlib.ReviewOutput
}
