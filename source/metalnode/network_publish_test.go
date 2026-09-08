package main

import (
	"strings"
	"testing"
)

func TestSocatPublishListenArg_includesBacklog(t *testing.T) {
	got := socatPublishListenArg(18001)
	wantPrefix := "TCP-LISTEN:18001,fork,reuseaddr,backlog="
	if !strings.HasPrefix(got, wantPrefix) {
		t.Fatalf("got %q, want prefix %q", got, wantPrefix)
	}
	if !strings.Contains(got, "backlog=4096") {
		t.Fatalf("got %q, want backlog=4096", got)
	}
	if !strings.HasSuffix(got, ",bind=0.0.0.0") {
		t.Fatalf("got %q, want bind=0.0.0.0 suffix", got)
	}
	// Default socat backlog (5) must never appear as the configured value.
	if strings.Contains(got, "backlog=5,") || strings.HasSuffix(got, "backlog=5") {
		t.Fatalf("got default-sized backlog: %q", got)
	}
}
