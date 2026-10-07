package knowledge

import (
	"strings"
	"testing"
	"testing/fstest"

	"naokiagents/service/core/domain/memory"
)

func proposal() memory.PlatformProposal {
	tags := []string{"node", "vite"}
	return memory.PlatformProposal{
		Note: memory.PlatformNote{
			SourceKey: memory.ProposalSourceKey(tags), Kind: memory.PlatformRecipe,
			Visibility: memory.VisibilityPrivate, Audience: []string{"naokifile"}, Tags: tags,
			Title: "Vite dev server: bind 0.0.0.0", Body: "RUN: npm run dev -- --host 0.0.0.0\n\n# Verify\nGET / returns HTML.",
			Status: memory.PlatformProposed,
		},
		Evidence: memory.PromotionEvidence{Orgs: 3, Repositories: 4, Helpful: 11},
	}
}

// The export is committed as a seed file, so the seed parser must read it back
// as the same note under the proposal's own key.
func TestRenderProposalParsesBackAsTheSameNote(t *testing.T) {
	p := proposal()
	f, err := RenderProposal(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Key != p.Note.SourceKey || f.Evidence != p.Evidence || !strings.HasPrefix(f.Path, "platform/proposed-") || !strings.HasSuffix(f.Path, ".md") {
		t.Fatalf("file = %+v", f)
	}
	if !strings.Contains(f.Content, "key: "+p.Note.SourceKey+"\n") ||
		!strings.Contains(f.Content, `"orgs":3,"repositories":4,"helpful":11`) {
		t.Fatalf("content:\n%s", f.Content)
	}
	n, key, err := Parse(f.Path, f.Content)
	if err != nil {
		t.Fatal(err)
	}
	if key != p.Note.SourceKey || n.SourceKey != p.Note.SourceKey {
		t.Fatalf("key=%q source key=%q, want %q", key, n.SourceKey, p.Note.SourceKey)
	}
	if n.Title != p.Note.Title || n.Body != p.Note.Body || n.Kind != memory.PlatformRecipe ||
		strings.Join(n.Tags, ",") != "node,vite" || strings.Join(n.Audience, ",") != "naokifile" ||
		n.Visibility != memory.VisibilityPrivate || n.Status != memory.PlatformActive {
		t.Fatalf("parsed = %+v", n)
	}
	if n.ContentHash != p.Note.ComputeHash() {
		t.Fatal("parsed hash differs from the proposal's")
	}

	// Dropped into the embedded directory, it sits with the other seeds.
	notes, err := parseDir(fstestFS(f.Path, f.Content), "platform")
	if err != nil || len(notes) != 1 || notes[0].SourceKey != p.Note.SourceKey {
		t.Fatalf("parseDir = %+v, %v", notes, err)
	}
}

func TestRenderProposalRefusesWhatCannotRoundTrip(t *testing.T) {
	for name, edit := range map[string]func(*memory.PlatformProposal){
		"seed key":       func(p *memory.PlatformProposal) { p.Note.SourceKey = "platform/x.md" },
		"two-line title": func(p *memory.PlatformProposal) { p.Note.Title = "One\ntwo" },
		"comma in tag":   func(p *memory.PlatformProposal) { p.Note.Tags = []string{"a,b"} },
		"empty body":     func(p *memory.PlatformProposal) { p.Note.Body = " " },
	} {
		p := proposal()
		edit(&p)
		if _, err := RenderProposal(p); err == nil {
			t.Errorf("%s: rendered", name)
		}
	}
}

func TestParseKeepsPathForOrdinarySeeds(t *testing.T) {
	n, _, err := Parse("platform/x.md", good)
	if err != nil || n.SourceKey != "platform/x.md" {
		t.Fatalf("source key = %q, %v", n.SourceKey, err)
	}
}

func fstestFS(path, content string) fstest.MapFS {
	return fstest.MapFS{path: &fstest.MapFile{Data: []byte(content)}}
}
