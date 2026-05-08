package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/codereview"
)

// Command carries the job-level inputs for the process step.
// VCS routing fields are always required; ticket context is optional so that
// webhook-triggered reviews can be processed without a backing ticket.
type Command struct {
	interfaces.UseCaseBaseCommand

	JobID string

	// VCS routing — mirrors the required Payload fields.
	InstallationID string
	RepoFullName   string
	PRNumber       int

	// Ticket context — empty for webhook-triggered reviews.
	TicketID  string
	AttemptID string
}

// ReviewOutput is the structured payload the LLM returns. All fields are
// populated by JSON-decoding the model's raw text response.
type ReviewOutput struct {
	Findings     []codereview.Finding `json:"findings"`
	LinesAdded   int                  `json:"lines_added"`
	LinesRemoved int                  `json:"lines_removed"`
	HasTests     bool                 `json:"has_tests"`
	Summary      string               `json:"summary"`
}

// Result carries the process step's conclusions forward to apply and publish.
type Result struct {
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
