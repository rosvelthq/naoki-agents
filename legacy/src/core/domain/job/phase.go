package job

type Phase string

const (
	PhaseIngestion      Phase = "ingestion"
	PhaseExploration    Phase = "exploration"
	PhaseSynthesis      Phase = "synthesis"
	PhasePlanning       Phase = "planning"
	PhaseImplementation Phase = "implementation"
	PhaseVerification   Phase = "verification"
)

var phaseOrder = []Phase{
	PhaseIngestion,
	PhaseExploration,
	PhaseSynthesis,
	PhasePlanning,
	PhaseImplementation,
	PhaseVerification,
}

func (p Phase) Next() (Phase, bool) {
	for i, phase := range phaseOrder {
		if phase == p && i+1 < len(phaseOrder) {
			return phaseOrder[i+1], true
		}
	}
	return "", false
}

func (p Phase) Index() int {
	for i, phase := range phaseOrder {
		if phase == p {
			return i
		}
	}
	return -1
}

func (p Phase) String() string {
	return string(p)
}

func Phases() []Phase {
	out := make([]Phase, len(phaseOrder))
	copy(out, phaseOrder)
	return out
}
