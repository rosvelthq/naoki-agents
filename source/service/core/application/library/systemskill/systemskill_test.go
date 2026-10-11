package systemskill_test

import (
	"regexp"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/systemskill"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	validateworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/validateworkspace"
	donetool "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
)

func allTools() []string {
	return []string{validateworkspace.Name, testworkspace.Name, donetool.Name}
}

func TestSkillsHaveStableIdentity(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, s := range systemskill.All() {
		if strings.TrimSpace(s.Slug) == "" || strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.Description) == "" {
			t.Fatalf("skill is not listable: %+v", s)
		}
		if seen[s.Slug] {
			t.Fatalf("duplicate slug %q", s.Slug)
		}
		seen[s.Slug] = true
		if len(s.Tools) == 0 {
			t.Fatalf("skill %q declares no tools, so it would attach everywhere", s.Slug)
		}
	}
}

// Backticked lowercase tokens are how skills reference tools. Every one must be
// declared — this is the guard against the failure that killed the previous
// attempt, where the prompt named four tools that never existed.
//
// The pattern deliberately does not require an underscore: single-word tools
// like done are exactly the ones a narrower pattern would wave through.
var toolToken = regexp.MustCompile("`([a-z][a-z0-9_]*)`")

func TestSkillsOnlyNameToolsTheyDeclare(t *testing.T) {
	t.Parallel()
	for _, s := range systemskill.All() {
		declared := map[string]bool{}
		for _, name := range append(append([]string{}, s.Tools...), s.Mentions...) {
			declared[name] = true
		}
		// Render under both worlds: every conditional paragraph must obey the rule.
		for _, mounted := range [][]string{s.Tools, allTools()} {
			body := s.Render(systemskill.NewCtx("EXECUTION", "project-1", mounted))
			for _, m := range toolToken.FindAllStringSubmatch(body, -1) {
				if !declared[m[1]] {
					t.Fatalf("skill %q references tool %q that it declares in neither Tools nor Mentions", s.Slug, m[1])
				}
			}
		}
	}
}

func TestSkillsDoNotAttachWithoutTheirTools(t *testing.T) {
	t.Parallel()
	for _, s := range systemskill.All() {
		// Drop one required tool; the skill must stay out of the prompt.
		partial := append([]string{}, s.Tools[1:]...)
		if s.AppliesTo(systemskill.NewCtx("EXECUTION", "project-1", partial)) {
			t.Fatalf("skill %q attached without %q mounted", s.Slug, s.Tools[0])
		}
	}
}

func TestRenderIsEmptyWithoutTools(t *testing.T) {
	t.Parallel()
	if got := systemskill.Render(systemskill.NewCtx("EXECUTION", "project-1", nil)); got != "" {
		t.Fatalf("expected no sections when nothing is mounted, got %q", got)
	}
}

func TestNaokifileSkillAttachesAndTeachesTheGate(t *testing.T) {
	t.Parallel()
	got := systemskill.Render(systemskill.NewCtx("EXECUTION", "project-1", allTools()))
	if !strings.Contains(got, "## Skill: NAOKIFILE authoring") {
		t.Fatalf("NAOKIFILE skill did not attach: %q", got)
	}
	for _, want := range []string{
		".naoki/NAOKIFILE",
		validateworkspace.Name,
		testworkspace.Name,
		"Completion is gated",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("skill body is missing %q", want)
		}
	}
}
