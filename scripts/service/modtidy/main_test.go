package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsGoDepRelevant(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"source/service/foo/bar.go", true},
		{"scripts/service/test/go.mod", true},
		{"scripts/service/test/go.sum", true},
		{"README.md", false},
	}
	for _, tc := range cases {
		if got := isGoDepRelevant(tc.path); got != tc.want {
			t.Errorf("isGoDepRelevant(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestFindGoMods_skipsVendor(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "a", "vendor"))
	mustWrite(t, filepath.Join(root, "a", "go.mod"), "module a\n")
	mustWrite(t, filepath.Join(root, "b", "go.mod"), "module b\n")

	mods, err := findGoMods(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 2 {
		t.Fatalf("len(mods) = %d, want 2: %v", len(mods), mods)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTidyRoots_CoverDestinationTree(t *testing.T) {
	for _, want := range []string{"source/services", "source/host", "source/platform"} {
		found := false
		for _, r := range tidyRoots {
			if r == want {
				found = true
			}
		}
		if !found {
			t.Errorf("tidyRoots is missing %q: %v", want, tidyRoots)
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
