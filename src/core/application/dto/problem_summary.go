package dto

type ProblemSummary struct {
	Summary            string
	RootCauseHypothesis string
	FilesInvolved      []string
	Constraints        []string
}
