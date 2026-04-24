package ticket_test

import (
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestParseComplexityTier(t *testing.T) {
	t.Parallel()
	got, err := ticket.ParseComplexityTier("STANDARD")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != ticket.ComplexityStandard {
		t.Fatalf("got %q", got)
	}
	if _, err := ticket.ParseComplexityTier("MEDIUM"); err == nil {
		t.Fatal("legacy MEDIUM tier must no longer parse")
	}
	if _, err := ticket.ParseComplexityTier("nope"); err == nil {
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
