package dto

type VerificationResult struct {
	Passed      bool
	Issues      []string
	Suggestions []string
}
