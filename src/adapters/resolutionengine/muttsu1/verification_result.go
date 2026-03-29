package muttsu1

// VerificationResult is the aggregate outcome of the verification phase.
type VerificationResult struct {
	Passed      bool     `json:"passed"`
	Issues      []string `json:"issues"`
	Suggestions []string `json:"suggestions"`
}

// CheckKind classifies a verification check.
type CheckKind string

const (
	CheckFileModified CheckKind = "file_modified"
	CheckFileCreated  CheckKind = "file_created"
	CheckFileDeleted  CheckKind = "file_deleted"
	CheckCommandRun   CheckKind = "command_run"
	CheckTestStrategy CheckKind = "test_strategy"
)

// VerificationCheck is a single, discrete verification item derived from a PlanStep.
type VerificationCheck struct {
	Kind        CheckKind
	StepOrder   int
	Description string
	File        string
	Command     string
}

// CheckEvidence holds the pre-fetched data for a single check.
type CheckEvidence struct {
	FileContent   string
	CommandOutput string
	FileExists    bool
	GatherError   string
	GitModified   bool   // True if file appears in git diff (verifiable change)
	GitStatus     string // Raw git status output for observable side effects
}

// CheckResult is the evaluation outcome of a single check.
type CheckResult struct {
	Check      VerificationCheck
	Passed     bool
	Reason     string
	Skipped    bool
	SkipReason string
}
