package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestSystemPrompt_GenericPlanning_NoCSS(t *testing.T) {
	for _, want := range []string{
		"UI/frontend",
		"backend/API",
		"order of operations",
	} {
		if !strings.Contains(SystemPrompt, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
	for _, avoid := range []string{"Tailwind", "styling solution", "visual/UI intent", "CSS"} {
		if strings.Contains(SystemPrompt, avoid) {
			t.Errorf("SystemPrompt must not contain UI/CSS rule %q", avoid)
		}
	}
}

func TestBuildUserPrompt_GenericSummaryRules_NoCSS(t *testing.T) {
	tk := &ticket.Ticket{ID: "t-1", Name: "Task", Description: "Do something"}
	body := BuildUserPrompt(tk, nil, []string{"t-1"})
	for _, want := range []string{
		"UI/frontend",
		"backend/API",
		"order of operations",
		"files or areas to touch",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("BuildUserPrompt missing %q", want)
		}
	}
	for _, avoid := range []string{"Tailwind", "styling solution", "visual/UI intent", "toolchain"} {
		if strings.Contains(body, avoid) {
			t.Errorf("BuildUserPrompt must not contain UI/CSS rule %q", avoid)
		}
	}
}
