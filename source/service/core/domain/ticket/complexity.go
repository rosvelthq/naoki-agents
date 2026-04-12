package ticket

import (
	"fmt"
)

// ComplexityTier is a coarse size estimate set by AI / internal jobs; exposed read-only in responses.
type ComplexityTier string

const (
	ComplexityTrivial ComplexityTier = "TRIVIAL"
	ComplexitySmall   ComplexityTier = "SMALL"
	ComplexityMedium  ComplexityTier = "MEDIUM"
	ComplexityLarge   ComplexityTier = "LARGE"
	ComplexityXLarge  ComplexityTier = "XLARGE"
)

// ParseComplexityTier parses and validates a tier string.
func ParseComplexityTier(s string) (ComplexityTier, error) {
	t := ComplexityTier(s)
	switch t {
	case ComplexityTrivial, ComplexitySmall, ComplexityMedium, ComplexityLarge, ComplexityXLarge:
		return t, nil
	default:
		return "", fmt.Errorf("invalid complexity tier: %q", s)
	}
}
