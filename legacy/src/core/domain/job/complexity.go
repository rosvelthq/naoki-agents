package job

type ComplexityTier string

const (
	ComplexitySimple   ComplexityTier = "simple"
	ComplexityStandard ComplexityTier = "standard"
	ComplexityComplex  ComplexityTier = "complex"
)

func (c ComplexityTier) CanEscalate() bool {
	return c != ComplexityComplex
}

func (c ComplexityTier) Next() (ComplexityTier, bool) {
	switch c {
	case ComplexitySimple:
		return ComplexityStandard, true
	case ComplexityStandard:
		return ComplexityComplex, true
	default:
		return c, false
	}
}

func (c ComplexityTier) String() string {
	return string(c)
}
