package ticket_test

import (
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestParseEffort(t *testing.T) {
	t.Parallel()
	got, err := ticket.ParseEffort("MODERATE")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != ticket.EffortModerate {
		t.Fatalf("got %q", got)
	}
	for _, legacy := range []struct {
		in   string
		want ticket.Effort
	}{
		{"SIMPLE", ticket.EffortLight},
		{"STANDARD", ticket.EffortModerate},
		{"COMPLEX", ticket.EffortHeavy},
	} {
		got, err := ticket.ParseEffort(legacy.in)
		if err != nil || got != legacy.want {
			t.Fatalf("%s: got %q err=%v", legacy.in, got, err)
		}
	}
	if _, err := ticket.ParseEffort("MEDIUM"); err == nil {
		t.Fatal("legacy MEDIUM tier must not parse")
	}
	if _, err := ticket.ParseEffort("nope"); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateConfidence(t *testing.T) {
	t.Parallel()
	if err := ticket.ValidateConfidence(nil); err != nil {
		t.Fatal(err)
	}
	v := 50
	if err := ticket.ValidateConfidence(&v); err != nil {
		t.Fatal(err)
	}
	v = 101
	if err := ticket.ValidateConfidence(&v); err == nil {
		t.Fatal("expected error for >100")
	}
	v = -1
	if err := ticket.ValidateConfidence(&v); err == nil {
		t.Fatal("expected error for <0")
	}
}
