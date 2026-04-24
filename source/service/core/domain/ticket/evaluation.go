package ticket

import "time"

// EvaluationSource distinguishes how a ticket evaluation row got into
// `ticket_evaluations`. v1 only emits "evaluation" (the automated agent);
// "human" is reserved for a future override path so the table never
// pretends a manual edit came from a job.
type EvaluationSource string

const (
	EvaluationSourceAutomated EvaluationSource = "evaluation"
	EvaluationSourceHuman     EvaluationSource = "human"
)

// Evaluation is one append-only row in `ticket_evaluations`. It is owned
// by the ticket aggregate — `SourceRef` is an opaque pointer back to
// whatever produced the row (e.g. a job ID) and is intentionally NOT a
// foreign key, since the producer (the `jobs` table) is generic.
type Evaluation struct {
	ID         string
	TicketID   string
	Verdict    EvaluationVerdict
	Complexity ComplexityTier // may be empty when verdict == AMBIGUOUS
	Confidence int            // 0..100
	Summary    string
	Reasoning  string
	Source     EvaluationSource
	SourceRef  *string
	CreatedAt  time.Time
}
