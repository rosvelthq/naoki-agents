package environments

import "testing"

func TestUserErrorSummary_portAllocated(t *testing.T) {
	got := UserErrorSummary("bind: port is already allocated")
	if got == "" || got == "bind: port is already allocated" {
		t.Fatalf("UserErrorSummary = %q", got)
	}
}

func TestUserErrorSummary_empty(t *testing.T) {
	if UserErrorSummary("") != "" {
		t.Fatal("expected empty")
	}
}

func TestUserErrorSummary_readinessFailures(t *testing.T) {
	tests := []string{
		"the app (RUN) exited before listening on port 3000: boom",
		"the app listens on 127.0.0.1:3000 only; bind it to 0.0.0.0",
		"nothing listened on port 3000 after 1m0s; listening ports: 8080(wildcard)",
	}
	for _, input := range tests {
		got := UserErrorSummary(input)
		if got == input || got == "" {
			t.Errorf("input=%q summary=%q", input, got)
		}
	}
}
