package dependencyanalyzer

// Confidence thresholds for dependency detection outcomes.
const (
	ThresholdAutoBlock = 0.7
	ThresholdSuggest   = 0.3
)

// ConfidenceAction classifies how a detected dependency should be handled.
type ConfidenceAction int

const (
	ActionLogOnly ConfidenceAction = iota
	ActionSuggest
	ActionAutoBlock
)

// ClassifyConfidence maps a confidence score to the handling band.
func ClassifyConfidence(confidence float64) ConfidenceAction {
	switch {
	case confidence > ThresholdAutoBlock:
		return ActionAutoBlock
	case confidence >= ThresholdSuggest:
		return ActionSuggest
	default:
		return ActionLogOnly
	}
}

// BlockerKind identifies the rule that produced a detection.
type BlockerKind string

const (
	BlockerKindTextualReference BlockerKind = "textual_reference"
	BlockerKindFileOverlap      BlockerKind = "file_overlap"
	BlockerKindMigration        BlockerKind = "migration_conflict"
)

// DetectedBlocker is a candidate dependency between two tickets.
type DetectedBlocker struct {
	DependentTicketID string
	BlockerTicketID   string
	Confidence        float64
	Kind              BlockerKind
	Reason            string
	Details           string
}

// AnalyzeResult aggregates pre-flight detections for one ticket.
type AnalyzeResult struct {
	TicketID string
	Blockers []DetectedBlocker
}
