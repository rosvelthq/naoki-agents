package create

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/backlog"
)

func TestResolveDesignStyle_DefaultsToMinimal(t *testing.T) {
	for _, in := range []string{"", "   ", "unknown-style"} {
		if got := resolveDesignStyle(in); got.Style != DefaultDesignStyle {
			t.Errorf("resolveDesignStyle(%q) = %q, want default %q", in, got.Style, DefaultDesignStyle)
		}
	}
}

func TestPrompts_CarryUniversalTasteRulesAndScopedAccents(t *testing.T) {
	const universalMarker = "TASTE & ANTI-SLOP RULES"
	// Every registered style (all are UI styles) must carry the universal rules.
	for key, spec := range designStyleRegistry {
		if !strings.Contains(spec.Prompt, universalMarker) {
			t.Errorf("style %q is missing the universal taste rules", key)
		}
	}

	// Style-specific accents must land only on their mapped style.
	accents := map[string]DesignStyle{
		"PREMIUM EDITORIAL ACCENTS (minimal)":       DesignStyleMinimal,
		"INDUSTRIAL / TACTICAL ACCENTS (brutalism)": DesignStyleBrutalism,
		"AGENCY-TIER ACCENTS (startup)":             DesignStyleStartup,
	}
	for marker, owner := range accents {
		for key, spec := range designStyleRegistry {
			has := strings.Contains(spec.Prompt, marker)
			if key == owner && !has {
				t.Errorf("style %q should contain accent %q", key, marker)
			}
			if key != owner && has {
				t.Errorf("style %q should NOT contain accent %q", key, marker)
			}
		}
	}
}

func TestResolveDesignStyle_NormalizesKey(t *testing.T) {
	for _, in := range []string{"neobrutalism", "  Neobrutalism  ", "NEOBRUTALISM"} {
		if got := resolveDesignStyle(in); got.Style != DesignStyleNeobrutalism {
			t.Errorf("resolveDesignStyle(%q) = %q, want %q", in, got.Style, DesignStyleNeobrutalism)
		}
	}
}

func TestDesignStyleSection_MinimalInstallsShadcnAsDefaultAndFollowsIt(t *testing.T) {
	section := designStyleSection(resolveDesignStyle("minimal"))
	for _, want := range []string{
		"## Visual style — Minimal",
		"### Setup (run once before building UI)",
		"Install shadcn/ui and keep it as the project's default",
		"npx shadcn@latest init",
		"### Design rules",
		"Compose every screen from shadcn/ui primitives",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("minimal section missing %q\n--- got ---\n%s", want, section)
		}
	}
}

func TestDesignStyleSection_NeobrutalismRendersAuthoredRules(t *testing.T) {
	section := designStyleSection(resolveDesignStyle("neobrutalism"))
	for _, want := range []string{
		"## Visual style — Neobrutalism",
		"### Design rules",
		"Hard rules — never break these",
		"3px solid #000",
		"box-shadow: 4px 4px 0 #000",
		"No gradients. No glassmorphism.",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("neobrutalism section missing %q\n--- got ---\n%s", want, section)
		}
	}
}

func TestDetectDesignStyle_PicksStyleFromStyleQuestion(t *testing.T) {
	spec, ok := detectDesignStyle([]Clarification{
		{Question: "Where will people use it?", Answer: "Browser"},
		{Question: "Which visual style do you prefer?", Answer: "Neobrutalism"},
	})
	if !ok || spec.Style != DesignStyleNeobrutalism {
		t.Fatalf("expected neobrutalism from style question, got %q ok=%v", spec.Style, ok)
	}
}

func TestMatchDesignStyleInText_DisambiguatesSubstringKeys(t *testing.T) {
	// "brutalism" is a substring of "neobrutalism"; the longer needle must win
	// so each answer resolves to the style the user actually named.
	cases := map[string]DesignStyle{
		"we want a neobrutalism vibe": DesignStyleNeobrutalism,
		"go with brutalism please":    DesignStyleBrutalism,
	}
	for answer, want := range cases {
		spec, ok := matchDesignStyleInText(answer)
		if !ok || spec.Style != want {
			t.Errorf("matchDesignStyleInText(%q) = %q ok=%v, want %q", answer, spec.Style, ok, want)
		}
	}
}

func TestDetectDesignStyle_MatchesLabelCaseInsensitive(t *testing.T) {
	spec, ok := detectDesignStyle([]Clarification{
		{Question: "¿Qué estilo visual quieres?", Answer: "prefiero algo minimal y limpio"},
	})
	if !ok || spec.Style != DesignStyleMinimal {
		t.Fatalf("expected minimal, got %q ok=%v", spec.Style, ok)
	}
}

func TestDetectDesignStyle_DefaultsWhenNoStyleMentioned(t *testing.T) {
	spec, ok := detectDesignStyle([]Clarification{
		{Question: "Who is the target user?", Answer: "Small teams"},
	})
	if ok {
		t.Errorf("expected no explicit match")
	}
	if spec.Style != DefaultDesignStyle {
		t.Errorf("expected default style, got %q", spec.Style)
	}
}

func TestStyleForCommand_ExplicitFieldWinsOverClarifications(t *testing.T) {
	spec := styleForCommand(Command{
		DesignStyle:    "neobrutalism",
		Clarifications: []Clarification{{Question: "style?", Answer: "minimal"}},
	})
	if spec.Style != DesignStyleNeobrutalism {
		t.Errorf("explicit field should win, got %q", spec.Style)
	}
}

func TestStyleForCommand_UnknownKeyFallsBackToClarifications(t *testing.T) {
	// A non-empty but unknown DesignStyle (typo/stale key) must still consult the
	// clarifications before defaulting, rather than silently defaulting.
	spec := styleForCommand(Command{
		DesignStyle:    "vaporwave",
		Clarifications: []Clarification{{Question: "style?", Answer: "neobrutalism"}},
	})
	if spec.Style != DesignStyleNeobrutalism {
		t.Errorf("unknown key should fall back to clarifications, got %q", spec.Style)
	}
}

func TestStyleForCommand_SkipFallsBackToDefault(t *testing.T) {
	// Empty field and no style mentioned = the user skipped the picker.
	if spec := styleForCommand(Command{DesignStyle: ""}); spec.Style != DefaultDesignStyle {
		t.Errorf("skip should apply default, got %q", spec.Style)
	}
	// Unknown explicit key also falls back to the default.
	if spec := styleForCommand(Command{DesignStyle: "vaporwave"}); spec.Style != DefaultDesignStyle {
		t.Errorf("unknown style should apply default, got %q", spec.Style)
	}
}

func TestDesignStyleCatalog_ListsStylesAndMarksDefault(t *testing.T) {
	catalog := DesignStyleCatalog()
	if len(catalog) != len(designStyleRegistry) {
		t.Fatalf("expected %d styles, got %d", len(designStyleRegistry), len(catalog))
	}
	defaults := 0
	for _, o := range catalog {
		if o.Key == "" || o.Label == "" {
			t.Errorf("catalog option missing key/label: %+v", o)
		}
		if o.Default {
			defaults++
			if o.Key != string(DefaultDesignStyle) {
				t.Errorf("default marked on %q, want %q", o.Key, DefaultDesignStyle)
			}
		}
	}
	if defaults != 1 {
		t.Errorf("exactly one style must be default, got %d", defaults)
	}
}

func TestDesignStyleSectionForCommand_UIProductUsesSelectedStyle(t *testing.T) {
	section := designStyleSectionForCommand(Command{
		Name:           "Trail",
		Backlog:        backlog.Backlog{ProductType: backlog.ProductTypeWeb},
		Clarifications: []Clarification{{Question: "Visual style?", Answer: "Neobrutalism"}},
	})
	if !strings.Contains(section, "## Visual style — Neobrutalism") {
		t.Errorf("expected neobrutalism section, got:\n%s", section)
	}
}

func TestDesignStyleSectionForCommand_APIProductHasNoStyle(t *testing.T) {
	if section := designStyleSectionForCommand(Command{
		Name:    "Ledger API",
		Backlog: backlog.Backlog{ProductType: backlog.ProductTypeAPI},
	}); section != "" {
		t.Errorf("api product has no UI and should get no visual style, got:\n%s", section)
	}
}

func TestDesignStyleSectionForCommand_UIProductDefaultsToMinimal(t *testing.T) {
	section := designStyleSectionForCommand(Command{
		Name:    "Trail",
		Backlog: backlog.Backlog{ProductType: backlog.ProductTypeWeb},
	})
	if !strings.Contains(section, "## Visual style — Minimal") {
		t.Errorf("expected minimal default, got:\n%s", section)
	}
}

func TestSpecializedSkills_SingleDesignSkillCarriesSelectedStyle(t *testing.T) {
	specs := buildSpecializedSkillSpecs(Command{
		Name:           "Trail",
		Backlog:        backlog.Backlog{ProductType: backlog.ProductTypeWeb},
		Clarifications: []Clarification{{Question: "Which visual style?", Answer: "Neobrutalism"}},
	})

	designCount := 0
	var design specializedSkillSpec
	for _, s := range specs {
		if strings.Contains(s.suffix, "Design") {
			designCount++
			design = s
		}
	}
	if designCount != 1 {
		t.Fatalf("expected exactly one design skill, got %d", designCount)
	}
	if !strings.Contains(design.content, "## Visual style — Neobrutalism") {
		t.Errorf("the design skill should embed the selected style\n--- got ---\n%s", design.content)
	}
}

func TestDesignStyleKeys_AreStableAndSorted(t *testing.T) {
	keys := designStyleKeys()
	want := []DesignStyle{
		DesignStyleBrutalism,
		DesignStyleMinimal,
		DesignStyleNative,
		DesignStyleNeobrutalism,
		DesignStyleStartup,
	}
	if len(keys) != len(want) {
		t.Fatalf("unexpected keys %v", keys)
	}
	for i, k := range want {
		if keys[i] != k {
			t.Errorf("keys[%d] = %q, want %q (full: %v)", i, keys[i], k, keys)
		}
	}
}
