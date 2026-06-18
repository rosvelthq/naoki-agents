package ticket

import "fmt"

// EvaluationVerdict is the post-evaluation branching signal from TICKETS_EVALUATION:
//
//   - EXECUTE   → ticket stays TODO; EXECUTION job enqueued.
//   - DECOMPOSE → ticket → BLOCKED (COMPLEX) + DECOMPOSITION job.
//   - AMBIGUOUS → ticket → BLOCKED (AMBIGUOUS); no follow-up job.
//   - UNWORKABLE → ticket → BLOCKED (UNWORKABLE); no follow-up job.
//
// The LLM emits verdict directly; [NormalizeVerdict] applies the confidence guardrail.
type EvaluationVerdict string

const (
	VerdictExecute    EvaluationVerdict = "EXECUTE"
	VerdictDecompose  EvaluationVerdict = "DECOMPOSE"
	VerdictAmbiguous  EvaluationVerdict = "AMBIGUOUS"
	VerdictUnworkable EvaluationVerdict = "UNWORKABLE"
)

// ParseEvaluationVerdict validates s as one of the agreed verdicts.
// Legacy aliases MEDIUM_OR_LOWER and COMPLEX normalize to EXECUTE and DECOMPOSE.
func ParseEvaluationVerdict(s string) (EvaluationVerdict, error) {
	switch EvaluationVerdict(s) {
	case VerdictExecute, VerdictDecompose, VerdictAmbiguous, VerdictUnworkable:
		return EvaluationVerdict(s), nil
	}
	switch s {
	case "MEDIUM_OR_LOWER":
		return VerdictExecute, nil
	case "COMPLEX":
		return VerdictDecompose, nil
	default:
		return "", fmt.Errorf("invalid evaluation verdict: %q", s)
	}
}

// DefaultAmbiguityThreshold is the conservative confidence floor below which
// an evaluation is forced to AMBIGUOUS regardless of the LLM verdict.
const DefaultAmbiguityThreshold = 60

// NormalizeVerdict applies the sole deterministic guardrail on the LLM verdict:
// confidence below threshold → AMBIGUOUS; otherwise the LLM verdict is kept.
// Pass threshold == 0 to use [DefaultAmbiguityThreshold].
func NormalizeVerdict(llmVerdict EvaluationVerdict, confidence, threshold int) EvaluationVerdict {
	if threshold <= 0 {
		threshold = DefaultAmbiguityThreshold
	}
	if confidence < threshold {
		return VerdictAmbiguous
	}
	return llmVerdict
}

// VerdictImpliesDecomposition reports whether the verdict should enqueue decomposition.
func VerdictImpliesDecomposition(v EvaluationVerdict) bool {
	return v == VerdictDecompose
}
