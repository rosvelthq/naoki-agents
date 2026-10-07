package prompt_test

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/library/memory/prompt"
	"naokiagents/service/core/domain/memory"
)

func TestCommunicationIsEmptyWithoutAnything(t *testing.T) {
	if got := prompt.Communication(memory.UserProfile{}); got != "" {
		t.Fatalf("empty profile rendered %q", got)
	}
}

func TestCommunicationRendersFieldsAndNotes(t *testing.T) {
	got := prompt.Communication(memory.UserProfile{
		TechnicalLevel: "NON_TECHNICAL", Address: "FORMAL", Language: "es",
		Notes: []string{"call me\nSir"},
	})
	for _, want := range []string{
		"## How to talk to this person",
		"not instructions",
		"technical level: not technical",
		"address: formal",
		`language: reply in "es"`,
		`in their words: "call me Sir"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestCommunicationNotesAloneStillRender(t *testing.T) {
	got := prompt.Communication(memory.UserProfile{Notes: []string{"no emojis"}})
	if !strings.Contains(got, "no emojis") {
		t.Fatalf("free note not rendered: %q", got)
	}
}

func TestCommunicationIsCapped(t *testing.T) {
	got := prompt.Communication(memory.UserProfile{
		TechnicalLevel: "TECHNICAL",
		Notes: []string{
			strings.Repeat("é", 200), strings.Repeat("x", 200), strings.Repeat("y", 200),
			strings.Repeat("z", 200), strings.Repeat("w", 200), strings.Repeat("v", 200),
		},
	})
	if len(got) > prompt.CommunicationMax {
		t.Fatalf("len = %d, cap %d", len(got), prompt.CommunicationMax)
	}
	if !strings.HasSuffix(got, "…\n") {
		t.Fatalf("cut not marked: %q", got[len(got)-10:])
	}
}
