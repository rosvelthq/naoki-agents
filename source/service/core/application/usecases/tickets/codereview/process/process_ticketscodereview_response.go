package process

import (
	"naokiagents/service/core/application/interfaces"
	codereviewlib "naokiagents/service/core/application/usecases/tickets/codereview/library"
	"naokiagents/service/core/domain/codereview"
)

type ReviewOutput = codereviewlib.ReviewOutput

type Response struct {
	interfaces.UseCaseBaseResult
	TicketID       string
	AttemptID      string
	PRNumber       int
	RepoKey        string
	InstallationID string
	Output         ReviewOutput
	Score          int
	Verdict        codereview.Verdict
}
