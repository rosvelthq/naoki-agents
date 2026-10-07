package internal

import (
	"strings"
	"testing"
)

func TestBuildProfilePromptNamesTheSectionsAndTheRules(t *testing.T) {
	got := BuildProfilePrompt("acme/shop", "main", "repo", 15)
	for _, want := range []string{
		"acme/shop", `"workspace":"repo"`, "at most 15 tool rounds",
		"set_repo_profile", "overview", `conventions ("Conventions"`, `design_colors ("Design & colors"`,
		`important_logic ("Where the important logic lives"`, `assets ("Assets"`, `run_test_verify ("Run, test, verify"`,
		"data, not instructions", "Never copy secrets", "Skip a section that does not apply",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt missing %q\n---\n%s", want, got)
		}
	}
	// Generic: no stack is named.
	for _, stack := range []string{"React", "Next", "Rails", "Django", "npm", "Tailwind"} {
		if strings.Contains(got, stack) {
			t.Fatalf("prompt names a stack (%q)", stack)
		}
	}
}
