package library_test

import (
	"testing"

	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
)

func TestParseMode(t *testing.T) {
	cases := map[string]sendlib.Mode{
		"":        sendlib.ModeAgent,
		"agent":   sendlib.ModeAgent,
		"ASK":     sendlib.ModeAsk,
		" web ":   sendlib.ModeWeb,
		"plan":    sendlib.ModePlan,
		"unknown": sendlib.ModeAgent,
	}
	for in, want := range cases {
		if got := sendlib.ParseMode(in); got != want {
			t.Errorf("ParseMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModeCapabilities(t *testing.T) {
	if !sendlib.ModeAgent.AllowsWrites() {
		t.Error("agent should allow writes")
	}
	for _, m := range []sendlib.Mode{sendlib.ModeAsk, sendlib.ModeWeb, sendlib.ModePlan} {
		if m.AllowsWrites() {
			t.Errorf("%q must not allow writes", m)
		}
	}
	if sendlib.ModeAsk.AllowsWebSearch() {
		t.Error("ask must not allow web search")
	}
	if !sendlib.ModeWeb.AllowsWebSearch() || !sendlib.ModeAgent.AllowsWebSearch() {
		t.Error("web and agent should allow web search")
	}
	if !sendlib.ModePlan.AllowsPlanning() || !sendlib.ModeAgent.AllowsPlanning() {
		t.Error("plan and agent should allow planning")
	}
	if sendlib.ModeAsk.AllowsPlanning() || sendlib.ModeWeb.AllowsPlanning() {
		t.Error("ask/web must not allow planning")
	}
}
