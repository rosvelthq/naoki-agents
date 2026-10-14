package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/library/communication"
	"naokiagents/service/core/domain/memory"
)

func TestSystemPromptForMode_AlwaysReturnsHelpPrompt(t *testing.T) {
	want := helpSystemPrompt + mcpSharingPrompt + "\n\n" + communication.PlainLanguage
	tests := []struct {
		name string
		mode Mode
	}{
		{name: "build", mode: ModeBuild},
		{name: "plan", mode: ModePlan},
		{name: "flexible", mode: ModeFlexible},
		{name: "unknown", mode: Mode("unknown")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SystemPromptForMode(tt.mode); got != want {
				t.Fatalf("SystemPromptForMode(%q) did not return the help prompt", tt.mode)
			}
			if got := SystemPromptForModeWithContext(tt.mode, ConversationContext{
				ProductType: "web",
				DesignStyle: "editorial",
			}); got != want {
				t.Fatalf("SystemPromptForModeWithContext(%q) did not return the help prompt", tt.mode)
			}
		})
	}
}

func TestHelpTopicsPrompt(t *testing.T) {
	if got := HelpTopicsPrompt(nil); got != "" {
		t.Fatalf("empty topics = %q", got)
	}
	topics := []memory.NoteRef{{ID: "a", Title: "First topic"}, {ID: "b", Title: "Second topic"}}
	got := HelpTopicsPrompt(topics)
	for _, want := range []string{"Rosvelt help topics", "- [a] First topic", "- [b] Second topic", "read the help topics first"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q: %s", want, got)
		}
	}
}

func TestHelpTopicsPromptCapsWithoutPartialLines(t *testing.T) {
	topics := make([]memory.NoteRef, 80)
	for i := range topics {
		topics[i] = memory.NoteRef{ID: "id", Title: strings.Repeat("topic ", 100)}
	}
	got := HelpTopicsPrompt(topics)
	if len(got) > 2*1024 {
		t.Fatalf("prompt is %d bytes", len(got))
	}
	if !strings.Contains(got, "read the help topics first") {
		t.Fatal("rule was dropped")
	}
}

func TestOrganizationMemoryPromptListsTitlesAndMemoryRead(t *testing.T) {
	got := OrganizationMemoryPrompt([]memory.NoteRef{{ID: "note-1", Title: "  Run   tests  "}})
	for _, want := range []string{"memory_read", "[note-1] Run tests"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q: %s", want, got)
		}
	}
}
