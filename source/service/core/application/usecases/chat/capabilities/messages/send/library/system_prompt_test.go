package library_test

import (
	"strings"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
)

func TestAgentPrompt_SeparatesDirectProjectCreationFromPlanningInterview(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModeAgent)

	for _, want := range []string{
		"Creating a new project directly",
		"Always infer the project name from the user's request",
		"never ask for the name",
		"This is not the planning interview above.",
		"Ask only for missing information required to choose the correct creation tool",
		"Do not ask for framework, stack, template approval, repository setup, or implementation details",
		"where people will use it",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("agent prompt missing %q\n--- prompt ---\n%s", want, prompt)
		}
	}

	if strings.Contains(prompt, "What should we call the app?") {
		t.Fatalf("agent prompt must not ask for app names\n--- prompt ---\n%s", prompt)
	}
}

func TestPrompt_IncludesUISupportedFormattingGuidance(t *testing.T) {
	for _, mode := range []sendlib.Mode{sendlib.ModeAsk, sendlib.ModeWeb, sendlib.ModePlan, sendlib.ModeAgent} {
		prompt := sendlib.SystemPromptForMode(mode)
		for _, want := range []string{
			"Formatting: write replies in Markdown",
			"Headings with #, ## or ###",
			"Tables with | cells |",
			"Avoid unsupported syntax such as blockquotes",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("prompt for mode %q missing %q\n--- prompt ---\n%s", mode, want, prompt)
			}
		}
	}
}

func TestPlanPrompt_PrefersFewUserFriendlyClarifications(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModePlan)

	for _, want := range []string{
		"Prefer exactly 3 high-signal questions",
		"Ask about device or surface, not stack",
		"Browser",
		"Phone",
		"Question style is strict: ask one clear, user-friendly question only",
		"naoki_choose_design_style",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("plan prompt missing %q\n--- prompt ---\n%s", want, prompt)
		}
	}

	if strings.Contains(prompt, "Include stack/framework names") {
		t.Fatalf("plan prompt must not suggest asking for stack/framework names\n--- prompt ---\n%s", prompt)
	}
}
