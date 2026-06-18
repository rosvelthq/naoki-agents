package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestSystemPrompt_DefaultNoSplit(t *testing.T) {
	for _, want := range []string{
		"Default to NOT splitting",
		`empty "children" array`,
		"typically 2-4, never more than 5",
		"VERBATIM",
		"one repo, one screen, one feature area",
	} {
		if !strings.Contains(SystemPrompt, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
}

func TestBuildUserPrompt_AllowsEmptyChildren(t *testing.T) {
	tk := &ticket.Ticket{ID: "t-1", Name: "Task", Description: "Do something"}
	body := BuildUserPrompt(tk, "")
	for _, want := range []string{
		"may be empty",
		"Prefer fewer, larger children",
		"why it stays whole",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("BuildUserPrompt missing %q", want)
		}
	}
}
