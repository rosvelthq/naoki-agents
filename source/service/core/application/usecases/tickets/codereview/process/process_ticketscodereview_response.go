package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/codereview"
)

type ReviewOutput struct {
	Findings     []codereview.Finding `json:"findings"`
	LinesAdded   int                  `json:"lines_added"`
	LinesRemoved int                  `json:"lines_removed"`
	HasTests     bool                 `json:"has_tests"`
	Summary      string               `json:"summary"`
}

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
