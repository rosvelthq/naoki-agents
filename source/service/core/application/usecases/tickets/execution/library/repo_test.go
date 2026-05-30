package library_test

import (
	"testing"

	execlib "naokiagents/service/core/application/usecases/tickets/execution/library"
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

func TestImageRef(t *testing.T) {
	got := execlib.ImageRef("127.0.0.1:5051", "naoki/naoki-build", "sha256:abc")
	want := "127.0.0.1:5051/naoki/naoki-build@sha256:abc"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if execlib.ImageRef("", "", "sha256:abc") != "sha256:abc" {
		t.Fatal("expected passthrough when host/repo empty")
	}
}
