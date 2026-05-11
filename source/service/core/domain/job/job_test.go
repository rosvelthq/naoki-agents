package job

import "testing"

func TestNew_Valid(t *testing.T) {
	j, err := New(KindEvaluation, []byte(`{"tickets":["t-1"]}`), "evaluation:t-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if j.Status != StatusQueued {
		t.Fatalf("new job should start QUEUED, got %q", j.Status)
	}
	if j.Idempotency != "evaluation:t-1" {
		t.Fatalf("unexpected idempotency: %q", j.Idempotency)
	}
	if j.Attempt != 1 || j.MaxAttempts != DefaultMaxAttempts {
		t.Fatalf("unexpected attempt counters: attempt=%d max=%d", j.Attempt, j.MaxAttempts)
	}
}

func TestNew_EmptyPayloadDefaultsToEmptyObject(t *testing.T) {
	j, err := New(KindEvaluation, nil, "evaluation:t-1")
	if err != nil {
		t.Fatal(err)
	}
	if string(j.Payload) != "{}" {
		t.Fatalf("nil payload should default to {}, got %q", j.Payload)
	}
}

func TestNew_Rejects(t *testing.T) {
	if _, err := New(KindEvaluation, nil, ""); err == nil {
		t.Fatal("expected error for missing idempotency")
	}
}

func TestKindIsValid(t *testing.T) {
	for _, k := range []Kind{KindEvaluation, KindExecution, KindDecomposition, KindCodeReview, KindNaokifileEvaluation} {
		if !k.IsValid() {
			t.Fatalf("%s must be valid", k)
		}
	}
	if Kind("BOGUS").IsValid() {
		t.Fatal("unknown kind must not be valid")
	}
}

func TestStatusTransitions(t *testing.T) {
	type c struct {
		from, to Status
		ok       bool
	}
	cases := []c{
		{StatusQueued, StatusRunning, true},
		{StatusQueued, StatusFinished, true},  // cancel
		{StatusRunning, StatusQueued, true},   // snooze / fail-with-retry
		{StatusRunning, StatusFinished, true}, // complete / exhausted / expire / cancel
		{StatusFinished, StatusQueued, false},
		{StatusFinished, StatusRunning, false},
		{StatusRunning, StatusRunning, true}, // no-op
	}
	for _, tc := range cases {
		got := tc.from.CanTransitionTo(tc.to)
		if got != tc.ok {
			t.Errorf("%s → %s: got %v want %v", tc.from, tc.to, got, tc.ok)
		}
	}
}

func TestStatusIsTerminal(t *testing.T) {
	for _, s := range []Status{StatusFinished} {
		if !s.IsTerminal() {
			t.Errorf("%s should be terminal", s)
		}
	}
	for _, s := range []Status{StatusQueued, StatusRunning} {
		if s.IsTerminal() {
			t.Errorf("%s should not be terminal", s)
		}
	}
}
