package gitpersist_test

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/library/gitpersist"
)

func TestIsProtectedIgnorePattern(t *testing.T) {
	t.Parallel()
	protected := []string{
		".naoki",
		".naoki/",
		"/.naoki/",
		"**/.naoki",
		"**/.naoki/",
		".naoki/**",
		"**/.naoki/**",
		".*",
		".*/",
	}
	for _, p := range protected {
		if !gitpersist.IsProtectedIgnorePattern(p) {
			t.Fatalf("%q should be protected", p)
		}
	}
	allowed := []string{
		"",
		"# .naoki comment",
		"!.naoki/",
		"node_modules/",
		".next/",
		".env",
		"src/",
	}
	for _, p := range allowed {
		if gitpersist.IsProtectedIgnorePattern(p) {
			t.Fatalf("%q should not be protected", p)
		}
	}
}

func TestProtectedIgnoreLinesAdded(t *testing.T) {
	t.Parallel()
	before := "node_modules/\n.next/\n"
	after := before + ".naoki/\n"
	got := gitpersist.ProtectedIgnoreLinesAdded(before, after)
	if len(got) != 1 || got[0] != ".naoki/" {
		t.Fatalf("got %#v", got)
	}
	if n := gitpersist.ProtectedIgnoreLinesAdded(after, after); len(n) != 0 {
		t.Fatalf("expected no new lines, got %#v", n)
	}
}

func TestGateGitignoreWrite(t *testing.T) {
	t.Parallel()
	before := "node_modules/\n"
	after := before + ".naoki/\n"
	if msg, ok := gitpersist.GateGitignoreWrite(before, after, false, ""); ok || !strings.Contains(msg, "WARNING") {
		t.Fatalf("ok=%v msg=%q", ok, msg)
	}
	if _, ok := gitpersist.GateGitignoreWrite(before, after, true, "short"); ok {
		t.Fatal("short reason must fail")
	}
	if _, ok := gitpersist.GateGitignoreWrite(before, after, true, "integration fixture hides naokifile for harness"); !ok {
		t.Fatal("confirmed write should pass")
	}
	if !gitpersist.IsGitignorePath("/workspace/.gitignore") || gitpersist.IsGitignorePath("src/main.go") {
		t.Fatal("IsGitignorePath")
	}
}

func TestStripProtectedIgnoreLines(t *testing.T) {
	t.Parallel()
	in := "node_modules/\n.naoki/\n.next/\n"
	out, removed := gitpersist.StripProtectedIgnoreLines(in)
	if len(removed) != 1 || removed[0] != ".naoki/" {
		t.Fatalf("removed=%#v", removed)
	}
	if strings.Contains(out, ".naoki") {
		t.Fatalf("cleaned still has .naoki: %q", out)
	}
	if !strings.Contains(out, "node_modules/") || !strings.Contains(out, ".next/") {
		t.Fatalf("cleaned lost safe lines: %q", out)
	}
}
