package ticket

import "fmt"

// EvaluationVerdict is the post-evaluation branching signal that drives the
// flow described in flows.en.md §Ticket Evaluation Flow §3:
//
//   - AMBIGUOUS       → ticket → BLOCKED (the agent recorded questions).
//   - COMPLEX         → ticket → BLOCKED + DECOMPOSITION job.
//   - MEDIUM_OR_LOWER → EXECUTION job is enqueued; ticket stays TODO.
//
// The verdict is derived from the (Complexity, Confidence) pair set on the
// ticket — see [DeriveVerdict] — rather than asked of the LLM, so the
// branching rule lives in one place and is easy to test.
type EvaluationVerdict string

const (
	VerdictAmbiguous     EvaluationVerdict = "AMBIGUOUS"
	VerdictComplex       EvaluationVerdict = "COMPLEX"
	VerdictMediumOrLower EvaluationVerdict = "MEDIUM_OR_LOWER"
)

// ParseEvaluationVerdict validates s as one of the known verdicts.
func ParseEvaluationVerdict(s string) (EvaluationVerdict, error) {
	v := EvaluationVerdict(s)
	switch v {
	case VerdictAmbiguous, VerdictComplex, VerdictMediumOrLower:
		return v, nil
	default:
		return "", fmt.Errorf("invalid evaluation verdict: %q", s)
	}
}

// DefaultAmbiguityThreshold is the conservative confidence floor below
// which an evaluation must mark the ticket Ambiguous regardless of
// complexity. Configurable per call to [DeriveVerdict] so tenants can
// tune how patient the system is with low-confidence agent runs.
const DefaultAmbiguityThreshold = 60

// DeriveVerdict applies the branching rule:
//
//	confidence < threshold       → AMBIGUOUS  (questions outweigh signal)
//	complexity == COMPLEX        → COMPLEX    (needs decomposition)
//	otherwise                    → MEDIUM_OR_LOWER (proceed to execution)
//
// Pass threshold == 0 to use [DefaultAmbiguityThreshold].
func DeriveVerdict(complexity ComplexityTier, confidence, threshold int) EvaluationVerdict {
	if threshold <= 0 {
		threshold = DefaultAmbiguityThreshold
	}
	if confidence < threshold {
		return VerdictAmbiguous
	}
	if complexity == ComplexityComplex {
		return VerdictComplex
	}
	return VerdictMediumOrLower
}
