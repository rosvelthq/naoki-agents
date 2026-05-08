package codereview

import "time"

// Verdict is the code-review outcome.
type Verdict string

const (
	VerdictApprove Verdict = "APPROVE"
	VerdictReject  Verdict = "REJECT"
)

// FindingKind classifies a code-review finding by severity.
type FindingKind string

const (
	FindingCritical    FindingKind = "CRITICAL"
	FindingImprovement FindingKind = "IMPROVEMENT"
	FindingMinor       FindingKind = "MINOR"
)

// Finding is one issue the model surfaced in its review.
type Finding struct {
	Kind        FindingKind `json:"kind"`
	File        string      `json:"file"`
	Description string      `json:"description"`
}

// Review is one row in `code_reviews`. Append-only; never updated after
// the apply step writes it.
type Review struct {
	ID        string
	TicketID  string
	AttemptID string
	JobID     string
	Verdict   Verdict
	Score     int
	Summary   string
	Findings  []Finding
	CreatedAt time.Time
}
