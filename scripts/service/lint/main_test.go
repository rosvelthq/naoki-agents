package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
)

func TestLintJobsDefault(t *testing.T) {
	t.Setenv("SERVICE_LINT_JOBS", "")
	// Unset if parent shell exported it.
	_ = os.Unsetenv("SERVICE_LINT_JOBS")
	got := lintJobs()
	want := runtime.GOMAXPROCS(0)
	if want < 1 {
		want = 1
	}
	if got != want {
		t.Fatalf("lintJobs() = %d, want GOMAXPROCS %d", got, want)
	}
}

func TestLintJobsOverride(t *testing.T) {
	t.Setenv("SERVICE_LINT_JOBS", "3")
	if got := lintJobs(); got != 3 {
		t.Fatalf("lintJobs() = %d, want 3", got)
	}
}

func TestParseGoMod(t *testing.T) {
	dir := t.TempDir()
	gomod := filepath.Join(dir, "go.mod")
	body := "module naokiagents/service/core/application\n\n" +
		"go 1.23\n\n" +
		"require (\n" +
		"\tnaokiagents/service/core/domain v0.0.0 // internal\n" +
		"\tnaokiagents/service/core/ports v0.0.0\n" +
		")\n\n" +
		"replace naokiagents/service/core/domain => ../domain\n"
	if err := os.WriteFile(gomod, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	path, reqs, err := parseGoMod(gomod)
	if err != nil {
		t.Fatal(err)
	}
	if path != "naokiagents/service/core/application" {
		t.Fatalf("module path = %q", path)
	}
	want := map[string]bool{
		"naokiagents/service/core/domain": true,
		"naokiagents/service/core/ports":  true,
	}
	if len(reqs) != len(want) {
		t.Fatalf("requires = %v, want %v", reqs, want)
	}
	for _, r := range reqs {
		if !want[r] {
			t.Fatalf("unexpected require %q", r)
		}
	}
}

// buildModGraph + withDependents: a change in domain must pull in ports and
// application (which import it), but not an unrelated module.
func TestModGraphDependents(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	domain := write("core/domain/go.mod", "module x/domain\n\ngo 1.23\n")
	ports := write("core/ports/go.mod", "module x/ports\n\ngo 1.23\n\nrequire x/domain v0.0.0\n")
	app := write("core/application/go.mod", "module x/app\n\ngo 1.23\n\nrequire (\n\tx/domain v0.0.0\n\tx/ports v0.0.0\n)\n")
	other := write("scripts/tool/go.mod", "module x/tool\n\ngo 1.23\n")

	g, err := buildModGraph(root, []string{domain, ports, app, other})
	if err != nil {
		t.Fatal(err)
	}

	scope := g.withDependents(map[string]bool{"core/domain": true})
	for _, want := range []string{"core/domain", "core/ports", "core/application"} {
		if !scope[want] {
			t.Fatalf("scope missing %q: %v", want, scope)
		}
	}
	if scope["scripts/tool"] {
		t.Fatalf("unrelated module pulled into scope: %v", scope)
	}
}

// owner resolves a file to the nearest (innermost) module when submodules nest.
func TestModGraphOwnerNested(t *testing.T) {
	g := &modGraph{dirs: []string{
		"core/application/services/currentorganization",
		"core/application",
	}}
	// dirs must be sorted longest-first for nested resolution.
	sortLongestFirst(g.dirs)
	got, ok := g.owner("core/application/services/currentorganization/svc.go")
	if !ok || got != "core/application/services/currentorganization" {
		t.Fatalf("owner = %q ok=%v, want innermost submodule", got, ok)
	}
	got, ok = g.owner("core/application/wire.go")
	if !ok || got != "core/application" {
		t.Fatalf("owner = %q ok=%v, want application", got, ok)
	}
	if _, ok := g.owner("docs/readme.md"); ok {
		t.Fatalf("unmapped file should have no owner")
	}
}

// selectModules with an empty base falls back to the full module list.
func TestSelectModulesFullScanWhenNoBase(t *testing.T) {
	all := []string{"a/go.mod", "b/go.mod"}
	got, reason := selectModules(t.TempDir(), all, "")
	if len(got) != len(all) {
		t.Fatalf("selectModules(base=\"\") = %v, want all", got)
	}
	if reason == "" {
		t.Fatal("expected a reason string")
	}
}

func sortLongestFirst(dirs []string) {
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
}

func TestFindGoModsSkipsVendor(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("module x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("a/go.mod")
	mustWrite("vendor/b/go.mod")
	mustWrite("c/node_modules/d/go.mod")

	mods, err := findGoMods(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || filepath.Base(filepath.Dir(mods[0])) != "a" {
		t.Fatalf("findGoMods = %v, want only a/go.mod", mods)
	}
}

func TestLintRoots_CoverDestinationTree(t *testing.T) {
	for _, want := range []string{"source/services", "source/host", "source/platform"} {
		found := false
		for _, r := range lintRoots {
			if r == want {
				found = true
			}
		}
		if !found {
			t.Errorf("lintRoots is missing %q: %v", want, lintRoots)
		}
	}
}

func TestFindGoMods_missingRootIsNotAnError(t *testing.T) {
	mods, err := findGoMods(filepath.Join(t.TempDir(), "source", "services"))
	if err != nil {
		t.Fatalf("missing root returned %v, want nil", err)
	}
	if len(mods) != 0 {
		t.Fatalf("mods = %v, want none", mods)
	}
}
