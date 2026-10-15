package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNkpodNeedsBuild(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dest := filepath.Join(dir, "nkpod")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !nkpodNeedsBuild(src, dest) {
		t.Fatal("missing dest should need build")
	}
	if err := os.WriteFile(dest, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(dest, past, past); err != nil {
		t.Fatal(err)
	}
	if !nkpodNeedsBuild(src, dest) {
		t.Fatal("newer source should need build")
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(dest, future, future); err != nil {
		t.Fatal(err)
	}
	if nkpodNeedsBuild(src, dest) {
		t.Fatal("newer dest should skip build")
	}
}

// Tools live in internal packages; a change there must rebuild nkpod too.
func TestNkpodNeedsBuildWatchesNestedPackages(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "naokipod")
	nested := filepath.Join(src, "internal", "fstools")
	dest := filepath.Join(dir, "nkpod")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	built := time.Now().Add(-time.Minute)
	old := built.Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(src, "main.go"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dest, built, built); err != nil {
		t.Fatal(err)
	}
	if nkpodNeedsBuild(src, dest) {
		t.Fatal("unchanged sources should skip build")
	}
	if err := os.WriteFile(filepath.Join(nested, "grep.go"), []byte("package fstools\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !nkpodNeedsBuild(src, dest) {
		t.Fatal("a newer file in a nested package should need build")
	}
}
