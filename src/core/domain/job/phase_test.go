package job_test

import (
	"testing"

	"naokiagents/core/domain/job"
)

func TestPhaseNext(t *testing.T) {
	tests := []struct {
		phase    job.Phase
		wantNext job.Phase
		wantOK   bool
	}{
		{job.PhaseIngestion, job.PhaseExploration, true},
		{job.PhaseExploration, job.PhaseSynthesis, true},
		{job.PhaseSynthesis, job.PhasePlanning, true},
		{job.PhasePlanning, job.PhaseImplementation, true},
		{job.PhaseImplementation, job.PhaseVerification, true},
		{job.PhaseVerification, "", false},
	}

	for _, tt := range tests {
		t.Run(string(tt.phase), func(t *testing.T) {
			next, ok := tt.phase.Next()
			if ok != tt.wantOK {
				t.Errorf("Next() ok = %v, want %v", ok, tt.wantOK)
			}
			if next != tt.wantNext {
				t.Errorf("Next() = %s, want %s", next, tt.wantNext)
			}
		})
	}
}

func TestPhaseIndex(t *testing.T) {
	phases := job.Phases()
	for i, p := range phases {
		if p.Index() != i {
			t.Errorf("Phase(%s).Index() = %d, want %d", p, p.Index(), i)
		}
	}
}

func TestPhasesReturnsAll(t *testing.T) {
	phases := job.Phases()
	if len(phases) != 6 {
		t.Errorf("Phases() len = %d, want 6", len(phases))
	}
}
