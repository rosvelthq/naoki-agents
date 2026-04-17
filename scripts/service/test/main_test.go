package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExcludeE2EPackage(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"example.com/foo/e2e/bar", true},
		{"example.com/foo/e2e", true},
		{"example.com/foo/e2etest", false},
		{"example.com/foo/api", false},
	}
	for _, tc := range cases {
		got := excludeE2EPackage(tc.path)
		if got != tc.want {
			t.Errorf("excludeE2EPackage(%q) = %v, want %v", tc.path, got, tc.want)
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
	seen := make(map[string]bool)
	for _, m := range mods {
		seen[m] = true
	}
	if !seen[filepath.Join(root, "a", "go.mod")] || !seen[filepath.Join(root, "b", "go.mod")] {
		t.Fatalf("unexpected mods: %v", mods)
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
