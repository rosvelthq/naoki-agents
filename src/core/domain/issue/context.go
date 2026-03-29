package issue

import "naokiagents/core/domain/job"

// IssueContext is the structured representation of an issue produced
// during the ingestion phase. It serves as the primary input to the pipeline.
type IssueContext struct {
	Objective     string
	Context       string
	RelevantFiles []string
	Constraints   []string
	RawIssue      *Issue

	ConfidenceScore        int
	ComplexityTier         job.ComplexityTier
	ClarificationQuestions []string
}
