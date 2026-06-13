package library_test

import (
	"testing"

	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
)

func TestSplitFullName(t *testing.T) {
	owner, name, err := execlib.SplitFullName("acme/app")
	if err != nil || owner != "acme" || name != "app" {
		t.Fatalf("got %q %q err=%v", owner, name, err)
	}
	if _, _, err := execlib.SplitFullName("bad"); err == nil {
		t.Fatal("expected error for bad full name")
	}
}
