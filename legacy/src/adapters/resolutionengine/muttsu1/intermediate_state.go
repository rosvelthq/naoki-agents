package muttsu1

// intermediateState bundles all data produced by earlier phases that later
// phases need.  It is serialized to JSON and stored in Checkpoint.ProgressSummary
// so that a resumed engine can restore the full pipeline context.
type intermediateState struct {
	ExplorationNotes ExplorationNotes `json:"exploration_notes"`
	ProblemSummary   ProblemSummary   `json:"problem_summary"`
	ImplSummary      string           `json:"impl_summary"`
}
