package ticket

import (
	"fmt"
)

// ComplexityTier is a coarse size estimate set by AI / internal jobs;
// exposed read-only in responses. Three tiers map cleanly to the
// post-evaluation branching:
//   - SIMPLE / STANDARD: ticket is workable as-is → ExecutionJob.
//   - COMPLEX: ticket needs decomposition → DecompositionJob (Blocked).
//
// The flow's "Ambiguous" branch is NOT a tier — it is derived from a low
// Confidence reading and lives outside this enum.
type ComplexityTier string

const (
	ComplexitySimple   ComplexityTier = "SIMPLE"
	ComplexityStandard ComplexityTier = "STANDARD"
	ComplexityComplex  ComplexityTier = "COMPLEX"
)

// ParseComplexityTier parses and validates a tier string.
func ParseComplexityTier(s string) (ComplexityTier, error) {
	t := ComplexityTier(s)
	switch t {
	case ComplexitySimple, ComplexityStandard, ComplexityComplex:
		return t, nil
	default:
		return "", fmt.Errorf("invalid complexity tier: %q", s)
	}
}
