package referencehints

import (
	"strings"
	"testing"
)

func TestPromptIncludesCandidatesAndEmptyResultGuidance(t *testing.T) {
	prompt := Prompt([]Resolution{
		{
			Ref: Ref{Label: "Heading", Route: "/home"},
			Candidates: []Candidate{{
				Path: "src/page.tsx", Line: 42, Snippet: "<h1>Personas que viven</h1>", Query: Query{Kind: QueryText},
			}},
		},
		{Ref: Ref{Label: "Button", Route: "/pricing"}},
	})
	for _, value := range []string{
		"## Selected element",
		"The user selected Heading on /home.",
		`- src/page.tsx:42 — text match: "<h1>Personas que viven</h1>"`,
		"no exact text match; the text may be generated or transformed",
	} {
		if !strings.Contains(prompt, value) {
			t.Fatalf("prompt %q does not contain %q", prompt, value)
		}
	}
}
