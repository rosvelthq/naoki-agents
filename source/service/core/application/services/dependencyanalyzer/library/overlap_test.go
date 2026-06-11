package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
)

func TestDetectFileOverlap_AboveThreshold(t *testing.T) {
	candidates := []string{"a.go", "b.go", "c.go", "d.go", "e.go", "f.go", "g.go", "h.go", "i.go", "j.go"}
	peer := []string{"a.go", "b.go", "c.go", "d.go"}
	got := library.DetectFileOverlap(candidates, peer)
	if got.SkippedNoInputs {
		t.Fatal("expected overlap run")
	}
	if got.OverlapRatio <= 0.30 {
		t.Fatalf("ratio = %v", got.OverlapRatio)
	}
	if got.Confidence <= 0.7 {
		t.Fatalf("confidence = %v, want > 0.7", got.Confidence)
	}
}

func TestDetectFileOverlap_EmptyCandidatesSkipped(t *testing.T) {
	got := library.DetectFileOverlap(nil, []string{"a.go"})
	if !got.SkippedNoInputs {
		t.Fatalf("got %+v", got)
	}
}
