package dto

type ProblemSummary struct {
	Summary             string      `json:"summary"`
	RootCauseHypothesis string      `json:"root_cause_hypothesis"`
	FilesInvolved       FlexStrings `json:"files_involved"`
	Constraints         FlexStrings `json:"constraints"`
}
