package muttsu1

// PipelineConfig holds configurable thresholds for pipeline intelligence features.
type PipelineConfig struct {
	// Confidence gate thresholds (0-100)
	ConfidenceHighThreshold int // continue processing if score >= this (default 80)
	ConfidenceLowThreshold  int // return immediately if score < this (default 50)

	// Escalation settings
	EscalationFailuresPerTier int // failures before escalating to next tier (default 2)
}

// DefaultPipelineConfig returns sensible defaults for pipeline configuration.
func DefaultPipelineConfig() PipelineConfig {
	return PipelineConfig{
		ConfidenceHighThreshold:   80,
		ConfidenceLowThreshold:    50,
		EscalationFailuresPerTier: 2,
	}
}
