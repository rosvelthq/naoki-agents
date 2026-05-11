package process

import (
	"naokiagents/service/core/application/interfaces"
)

// Command is the digested input to [UseCase.Execute].
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is the originating job's UUID. Surfaced into the apply step
	// for the audit row's source_ref.
	JobID string

	// TicketID is the parent ticket to decompose.
	TicketID string

	// EvaluationRef is the ticket_evaluations.id row whose COMPLEX
	// verdict triggered this job.
	EvaluationRef string
}

// ChildTicket is one entry in the decomposition plan. Labels is
// agent-suggested and may be nil; the apply step decides which to keep.
type ChildTicket struct {
	Title  string
	Body   string
	Labels []string
}

// Result is everything the apply step needs to persist + enqueue:
// the parent ticket id, the validated children, and the audit text.
type Result struct {
	interfaces.UseCaseBaseResult

	JobID    string
	ParentID string

	Children []ChildTicket

	// Summary is a short human-readable description of the split (ends
	// up in `ticket_decompositions.summary` and the tracker comment).
	Summary string
	// Reasoning is the agent's longer trace; goes into the audit row.
	Reasoning string
}

// MinChildren / MaxChildren bound the agent's response. The lower bound
// (2) enforces "decomposition actually splits the ticket"; the upper
// bound (10) is a soft cap to keep follow-up evaluation throughput sane.
// Out-of-range counts are non-crash-class — apply marks the row Failed
// without retry.
const (
	MinChildren       = 2
	MaxChildren       = 10
	MaxTitleLength    = 200
	MaxLabelsPerChild = 8
)
