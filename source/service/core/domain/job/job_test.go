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
	if j.Attempt != 0 || j.MaxAttempts != DefaultMaxAttempts {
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
	cases := map[string]struct {
		kind Kind
		key  string
	}{
		"invalid kind": {Kind("BOGUS"), "k"},
		"missing key":  {KindEvaluation, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(c.kind, nil, c.key); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

func TestKindIsValid(t *testing.T) {
	for _, k := range []Kind{KindEvaluation, KindExecution, KindDecomposition, KindCodeReview} {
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
		{StatusQueued, StatusCancelled, true},
		{StatusQueued, StatusSucceeded, false},
		{StatusRunning, StatusSucceeded, true},
		{StatusRunning, StatusFailed, true},
		{StatusRunning, StatusQueued, true}, // Fail-with-retry re-enqueue
		{StatusSucceeded, StatusQueued, false},
		{StatusFailed, StatusRunning, false},
		{StatusCancelled, StatusQueued, false},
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
	for _, s := range []Status{StatusSucceeded, StatusFailed, StatusCancelled} {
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
