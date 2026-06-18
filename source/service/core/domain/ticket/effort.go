package ticket

import "fmt"

// Effort estimates how much work the ticket requires (size/resources).
// It is orthogonal to EvaluationVerdict, which gates decomposition vs execution.
type Effort string

const (
	EffortLight    Effort = "LIGHT"
	EffortModerate Effort = "MODERATE"
	EffortHeavy    Effort = "HEAVY"
)

// ParseEffort validates s as a known effort tier. Legacy complexity aliases
// (SIMPLE/STANDARD/COMPLEX) are accepted for historical rows and events.
func ParseEffort(s string) (Effort, error) {
	switch Effort(s) {
	case EffortLight, EffortModerate, EffortHeavy:
		return Effort(s), nil
	}
	switch s {
	case "SIMPLE":
		return EffortLight, nil
	case "STANDARD":
		return EffortModerate, nil
	case "COMPLEX":
		return EffortHeavy, nil
	default:
		return "", fmt.Errorf("invalid effort: %q", s)
	}
}
