package library_test

import (
	"testing"

	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
)

func TestParseMode(t *testing.T) {
	cases := map[string]sendlib.Mode{
		"":         sendlib.ModeFlexible,
		"flexible": sendlib.ModeFlexible,
		"FLEXIBLE": sendlib.ModeFlexible,
		" build ":  sendlib.ModeBuild,
		"plan":     sendlib.ModePlan,
		// Legacy/unknown modes collapse to the default flexible flow.
		"agent":   sendlib.ModeFlexible,
		"ask":     sendlib.ModeFlexible,
		"web":     sendlib.ModeFlexible,
		"simple":  sendlib.ModeFlexible,
		"unknown": sendlib.ModeFlexible,
	}
	for in, want := range cases {
		if got := sendlib.ParseMode(in); got != want {
			t.Errorf("ParseMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModeStrict(t *testing.T) {
	for _, m := range []sendlib.Mode{sendlib.ModeBuild, sendlib.ModePlan} {
		if !m.Strict() {
			t.Errorf("%q must be strict (deterministic full-package outcome)", m)
		}
	}
	if sendlib.ModeFlexible.Strict() {
		t.Error("flexible must not be strict")
	}
}
