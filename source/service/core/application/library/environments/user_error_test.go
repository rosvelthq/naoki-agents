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
