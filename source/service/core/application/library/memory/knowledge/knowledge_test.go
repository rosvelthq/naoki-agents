package knowledge

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"naokiagents/service/core/domain/memory"
)

func TestEveryEmbeddedSeedParses(t *testing.T) {
	notes, err := Platform()
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) < 27 {
		t.Fatalf("got %d seeds, want at least 27", len(notes))
	}
	keys := map[string]bool{}
	for _, n := range notes {
		if keys[n.SourceKey] {
			t.Fatalf("duplicate source key %s", n.SourceKey)
		}
		keys[n.SourceKey] = true
		// A merged platform proposal keeps its proposal key as source key.
		if !strings.HasPrefix(n.SourceKey, "platform/") && !memory.IsProposalKey(n.SourceKey) || n.ContentHash == "" {
			t.Fatalf("unexpected seed %+v", n)
		}
		if err := n.Validate(); err != nil {
			t.Fatalf("%s: %v", n.SourceKey, err)
		}
	}
}

func TestHelpSeedsArePublicAssistantFAQs(t *testing.T) {
	notes, err := Platform()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, n := range notes {
		if !strings.HasPrefix(n.SourceKey, "platform/help-") {
			continue
		}
		count++
		if n.Kind != memory.PlatformFAQ || n.Visibility != memory.VisibilityPublic || !slices.Contains(n.Audience, "assistant") {
			t.Fatalf("%s must be a public assistant FAQ: %+v", n.SourceKey, n)
		}
	}
	if count < 12 || count > 18 {
		t.Fatalf("got %d help seeds, want 12 through 18", count)
	}
}

func TestVisualSitesImageryIsAPublicSessionGuide(t *testing.T) {
	notes, err := Platform()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.SourceKey != "platform/visual-sites-imagery.md" {
			continue
		}
		if n.Kind != memory.PlatformFAQ || n.Visibility != memory.VisibilityPublic ||
			!slices.Equal(n.Audience, []string{"session"}) || n.PublicSummary == "" ||
			!slices.Equal(n.Tags, []string{"design", "images", "landing", "frontend"}) {
			t.Fatalf("unexpected imagery guide: %+v", n)
		}
		return
	}
	t.Fatal("visual sites imagery guide not embedded")
}

const good = `---
key: recipe/x
scope: PLATFORM
kind: RECIPE
audience: [naokifile, assistant]
tags: [vite, "next"]
evidence: [m1]
---
# Bind vite to all hosts

Body line one.

# not a title
more
`

func TestParseReadsFrontmatterTitleAndBody(t *testing.T) {
	n, key, err := Parse("platform/x.md", good)
	if err != nil {
		t.Fatal(err)
	}
	if key != "recipe/x" || n.SourceKey != "platform/x.md" || n.Kind != memory.PlatformRecipe {
		t.Fatalf("got %+v key %q", n, key)
	}
	if n.Title != "Bind vite to all hosts" || !strings.HasPrefix(n.Body, "Body line one.") || !strings.Contains(n.Body, "# not a title") {
		t.Fatalf("title/body = %q / %q", n.Title, n.Body)
	}
	if strings.Join(n.Tags, ",") != "vite,next" || strings.Join(n.Audience, ",") != "naokifile,assistant" {
		t.Fatalf("lists = %v %v", n.Tags, n.Audience)
	}
}

func TestParsePublicNeedsASummary(t *testing.T) {
	pub := strings.Replace(good, "evidence: [m1]", "visibility: public", 1)
	if _, _, err := Parse("platform/x.md", pub); err == nil {
		t.Fatal("public without summary accepted")
	}
	pub = strings.Replace(pub, "visibility: public", "visibility: public\npublic_summary: \"Vite needs a bind host.\"", 1)
	n, _, err := Parse("platform/x.md", pub)
	if err != nil || n.Visibility != memory.VisibilityPublic || n.PublicSummary != "Vite needs a bind host." {
		t.Fatalf("n=%+v err=%v", n, err)
	}
}

func TestParseRejectsBadSeeds(t *testing.T) {
	cases := map[string]string{
		"no frontmatter": "# Title\nbody",
		"unterminated":   "---\nkey: a\n# Title",
		"no key":         strings.Replace(good, "key: recipe/x\n", "", 1),
		"wrong scope":    strings.Replace(good, "PLATFORM", "ORG", 1),
		"unknown field":  strings.Replace(good, "evidence", "evidance", 1),
		"bad kind":       strings.Replace(good, "RECIPE", "POEM", 1),
		"no title":       "---\nkey: a\nscope: PLATFORM\nkind: FAQ\n---\nbody only",
		"empty body":     "---\nkey: a\nscope: PLATFORM\nkind: FAQ\n---\n# Title only",
		"long body":      strings.Replace(good, "Body line one.", strings.Repeat("x", memory.BodyMax+1), 1),
		"bad visibility": strings.Replace(good, "evidence: [m1]", "visibility: secret", 1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := Parse("platform/x.md", raw); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestParseDirRejectsDuplicateKeys(t *testing.T) {
	fsys := fstest.MapFS{
		"platform/a.md": {Data: []byte(good)},
		"platform/b.md": {Data: []byte(good)},
	}
	if _, err := parseDir(fsys, "platform"); err == nil {
		t.Fatal("duplicate frontmatter key accepted")
	}
}
