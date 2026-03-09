package dto

type ProblemSummary struct {
	Summary             string   `json:"summary"`
	RootCauseHypothesis string   `json:"root_cause_hypothesis"`
	FilesInvolved       []string `json:"files_involved"`
	Constraints         []string `json:"constraints"`
}
