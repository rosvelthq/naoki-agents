package main

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollect_FindsEachRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	write(t, root, "source/service/core/application/usecases/tickets/resources/tickets/create/create_execute.go",
		`package create
import (
	_ "naokiagents/service/core/application/services/ticketmove"
	_ "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	_ "naokiagents/service/core/application/usecases/workspace/library/shell"
)`)
	write(t, root, "source/service/core/application/services/projects/service.go",
		`package projects
import (
	"log"
	_ "naokiagents/service/core/application/usecases/projects/resources/projects/create"
)
var _ = log.Printf`)
	write(t, root, "source/service/core/domain/utilities/array/array.go", `package array`)
	write(t, root, "source/service/core/application/usecases/tickets/resources/tickets/create/create_test.go",
		`package create
import _ "naokiagents/service/core/application/services/ticketmove"`)

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}

	wantRules := map[string]int{
		"usecase-imports-concrete-service": 1,
		"usecase-imports-usecase":          1, // library import is allowed, leaf import is not
		"service-imports-usecase":          1,
		"core-imports-log":                 1,
		"service-root-filename":            1,
		"forbidden-dir-name":               1,
	}
	counts := map[string]int{}
	for _, v := range got {
		counts[v.Rule]++
	}
	for rule, want := range wantRules {
		if counts[rule] != want {
			t.Errorf("rule %s: got %d violations, want %d (all: %v)", rule, counts[rule], want, got)
		}
	}
	if len(got) != 6 {
		t.Errorf("total violations: got %d, want 6: %v", len(got), got)
	}
}

func TestDiff_SplitsNewAndFixed(t *testing.T) {
	t.Parallel()
	current := []Violation{
		{Rule: "core-imports-log", Path: "a.go", Detail: "log"},
		{Rule: "service-root-filename", Path: "b/service.go"},
	}
	baseline := map[string]bool{
		current[0].Key():          true,
		"forbidden-dir-name\tgone": true,
	}

	fresh, fixed := Diff(current, baseline)
	if len(fresh) != 1 || fresh[0].Rule != "service-root-filename" {
		t.Fatalf("fresh: got %v", fresh)
	}
	if len(fixed) != 1 || fixed[0] != "forbidden-dir-name\tgone" {
		t.Fatalf("fixed: got %v", fixed)
	}
}
