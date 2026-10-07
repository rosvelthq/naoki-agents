package internal

import (
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestLoopStateKeepsFailuresMostRecentFirstAndTheLastCanonical(t *testing.T) {
	s := NewLoopState("r", "r", output.Discard, nil, 3, nil)
	if len(s.Failures()) != 0 || s.LastCanonical() != nil {
		t.Fatal("fresh state is not empty")
	}
	s.RecordFailure("one")
	s.RecordFailure("two")
	s.RecordCanonical([]byte("v2"))
	got := s.Failures()
	if len(got) != 2 || got[0] != "two" || got[1] != "one" || s.LastFailure() != "two" {
		t.Fatalf("failures = %v last = %q", got, s.LastFailure())
	}
	if string(s.LastCanonical()) != "v2" {
		t.Fatalf("canonical = %q", s.LastCanonical())
	}
}
