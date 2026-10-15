package memorytools_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/memory/repoprofile"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/memorytools"
	"naokiagents/service/core/ports/output"
)

func TestSetRepoProfileSchemaNamesEverySection(t *testing.T) {
	s := memorytools.NewSetRepoProfile(&memorytools.RepoProfileBuffer{}).Schema()
	if s.Name != "set_repo_profile" {
		t.Fatalf("name %q", s.Name)
	}
	raw := string(s.Schema)
	for _, key := range []string{"overview", "conventions", "run_test_verify"} {
		if !strings.Contains(raw, `"`+key+`"`) {
			t.Fatalf("schema misses %q: %s", key, raw)
		}
	}
}

func TestSetRepoProfileBuffersSectionsAcrossCalls(t *testing.T) {
	buf := &memorytools.RepoProfileBuffer{}
	tool := memorytools.NewSetRepoProfile(buf)
	ctx := context.Background()
	if !buf.Empty() {
		t.Fatal("new buffer not empty")
	}

	out, _ := tool.Execute(ctx, call(t, map[string]string{"conventions": "first", "overview": "map"}))
	if !strings.Contains(out.Content, "saved: conventions, overview") || !strings.Contains(out.Content, "run_test_verify") {
		t.Fatalf("out = %q", out.Content)
	}
	out, _ = tool.Execute(ctx, call(t, map[string]string{"conventions": "second", "run_test_verify": "go test ./..."}))
	if out.Abort || !strings.Contains(out.Content, "saved: conventions, run_test_verify") {
		t.Fatalf("out = %q", out.Content)
	}
	if buf.Overview != "map" || buf.Sections["Conventions"] != "second" || buf.Sections["Run, test, verify"] != "go test ./..." || len(buf.Sections) != 2 {
		t.Fatalf("buffer = %+v", buf)
	}
	// An empty value neither saves nor erases.
	_, _ = tool.Execute(ctx, call(t, map[string]string{"conventions": "  "}))
	if buf.Sections["Conventions"] != "second" {
		t.Fatal("blank value erased a section")
	}
}

func TestSetRepoProfileValidates(t *testing.T) {
	buf := &memorytools.RepoProfileBuffer{}
	tool := memorytools.NewSetRepoProfile(buf)
	ctx := context.Background()
	for name, tc := range map[string]struct {
		args any
		want string
	}{
		"bad json":     {nil, "invalid arguments"},
		"nothing":      {map[string]string{}, "nothing to save"},
		"unknown":      {map[string]string{"secrets": "x"}, "secrets is not a profile section"},
		"removed":      {map[string]string{"assets": "public/"}, "assets is not a profile section"},
		"too long":     {map[string]string{"conventions": strings.Repeat("é", repoprofile.SectionMax+1)}, "conventions must be at most 1500"},
		"long map":     {map[string]string{"overview": strings.Repeat("x", repoprofile.OverviewMax+1)}, "overview must be at most 2000"},
		"looks secret": {map[string]string{"run_test_verify": "git clone with ghp_" + strings.Repeat("a1", 15)}, "secret"},
	} {
		c := call(t, tc.args)
		if name == "bad json" {
			c = output.LLMToolCall{Arguments: []byte(`{"assets": 3}`)}
		}
		out, err := tool.Execute(ctx, c)
		if err != nil || out.Abort || !strings.Contains(out.Content, tc.want) {
			t.Fatalf("%s: out=%q err=%v", name, out.Content, err)
		}
	}
	if !buf.Empty() {
		t.Fatalf("invalid calls changed the buffer: %+v", buf)
	}

	// A valid section is kept even when another in the same call is refused.
	out, _ := tool.Execute(ctx, call(t, map[string]string{"run_test_verify": "go test ./...", "secrets": "x"}))
	if !strings.Contains(out.Content, "saved: run_test_verify") || !strings.Contains(out.Content, "not saved: secrets") || buf.Sections["Run, test, verify"] != "go test ./..." {
		t.Fatalf("partial: %q %+v", out.Content, buf)
	}
}
