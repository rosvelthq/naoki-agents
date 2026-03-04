package lsp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectLanguage_Go(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module m\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := DetectLanguage(dir, filepath.Join(dir, "x.go")); got != "go" {
		t.Errorf("DetectLanguage(go.mod dir, x.go) = %q, want go", got)
	}
}

func TestDetectLanguage_Extension(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/a/b/c.go", "go"},
		{"/a/b/c.ts", "typescript"},
		{"/a/b/c.py", "python"},
	}
	for _, tt := range tests {
		if got := DetectLanguage("", tt.path); got != tt.want {
			t.Errorf("DetectLanguage(_, %q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}
