package main

import "testing"

func TestParseComposePS(t *testing.T) {
	states := parseComposePS([]byte("mailpit-smtp\trunning\ncompose-registry\texited (0)\n"))
	if states["mailpit-smtp"] != "running" {
		t.Fatalf("mailpit-smtp: got %q", states["mailpit-smtp"])
	}
	if states["compose-registry"] != "exited (0)" {
		t.Fatalf("compose-registry: got %q", states["compose-registry"])
	}
}

func TestSupabaseReadyLine(t *testing.T) {
	raw := "API_URL=http://127.0.0.1:11021\nDB_URL=postgresql://postgres:postgres@127.0.0.1:11022/postgres\n"
	if !supabaseReadyLine.MatchString(raw) {
		t.Fatal("expected ready")
	}
	if supabaseReadyLine.MatchString("stopped\n") {
		t.Fatal("expected not ready")
	}
}
