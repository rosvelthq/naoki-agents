package ticket

import "naokiagents/service/core/domain/utilities/maps"

// Agentic is the orthogonal "what is the agent doing" tag attached to
// some statuses. NULL/empty means "no agent activity in this status".
//
// Mirrors the SQL CHECK in
// supabase/migrations/20260509055730_create_ticket_trackers_tables.sql.
type Agentic string

const (
	AgenticQueued          Agentic = "QUEUED"
	AgenticRunning         Agentic = "RUNNING"
	AgenticReturned        Agentic = "RETURNED"
	AgenticReevaluating    Agentic = "REEVALUATING"
	AgenticEvaluating      Agentic = "EVALUATING"
	AgenticEvaluated       Agentic = "EVALUATED"
	AgenticReviewing       Agentic = "REVIEWING"
	AgenticIndeterminate   Agentic = "INDETERMINATED"
	AgenticApproved        Agentic = "APPROVED"
	AgenticRejected        Agentic = "REJECTED"
	AgenticMergeFailed     Agentic = "MERGE_FAILED"
	AgenticReviewFailed    Agentic = "REVIEW_FAILED"
	AgenticAmbiguous       Agentic = "AMBIGUOUS"
	AgenticComplex         Agentic = "COMPLEX"
	AgenticDecomposing     Agentic = "DECOMPOSING"
	AgenticUnworkable      Agentic = "UNWORKABLE"
	AgenticDependency      Agentic = "DEPENDENCY"
	AgenticProactive       Agentic = "PROACTIVE"
	AgenticAutomatic       Agentic = "AUTOMATIC"
)

// allowedAgentic is the per-status set of legal Agentic values. Same
// shape as validTransitions in status.go.
var allowedAgentic = map[Status][]Agentic{
	StatusBacklog:    {},
	StatusToDo:       {AgenticQueued, AgenticReturned, AgenticReevaluating, AgenticEvaluating, AgenticEvaluated},
	StatusInProgress: {AgenticRunning},
	StatusInReview:   {AgenticQueued, AgenticReviewing, AgenticIndeterminate, AgenticApproved, AgenticRejected, AgenticMergeFailed, AgenticReviewFailed},
	StatusBlocked:    {AgenticAmbiguous, AgenticComplex, AgenticDecomposing, AgenticUnworkable, AgenticDependency, AgenticProactive},
	StatusDone:       {AgenticAutomatic},
	StatusDelivered:  {AgenticAutomatic},
	StatusCancelled:  {},
}

// AllowsAgentic reports whether `a` is a legal agentic value for status `s`.
// `a == ""` (no agentic) is always allowed.
func (s Status) AllowsAgentic(a Agentic) bool {
	if a == "" {
		return true
	}
	return maps.KeyHasItem(allowedAgentic, s, a)
}
