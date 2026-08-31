package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGuestAgentNeedsBuild(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dest := filepath.Join(dir, "guest-agent")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !guestAgentNeedsBuild(src, dest) {
		t.Fatal("missing dest should need build")
	}
	if err := os.WriteFile(dest, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(dest, past, past); err != nil {
		t.Fatal(err)
	}
	if !guestAgentNeedsBuild(src, dest) {
		t.Fatal("newer source should need build")
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(dest, future, future); err != nil {
		t.Fatal(err)
	}
	if guestAgentNeedsBuild(src, dest) {
		t.Fatal("newer dest should skip build")
	}
}
