package library

import "naokiagents/service/core/domain/codereview"

// ReviewOutput is structured PR review output from the code review agent loop.
type ReviewOutput struct {
	Findings     []codereview.Finding
	LinesAdded   int
	LinesRemoved int
	HasTests     bool
	Summary      string
}
