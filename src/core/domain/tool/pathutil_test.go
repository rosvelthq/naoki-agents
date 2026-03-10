package tool_test

import (
	"os"
	"path/filepath"
	"testing"

	"naokiagents/core/domain/tool"
)

func TestValidatePath(t *testing.T) {
	root := t.TempDir()

	// Create a subdirectory for testing.
	if err := os.MkdirAll(filepath.Join(root, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		rel     string
		wantErr bool
	}{
		{"simple file", "foo.go", false},
		{"nested file", "subdir/bar.go", false},
		{"dot path", ".", false},
		{"absolute path rejected", "/etc/passwd", true},
		{"traversal blocked", "../escape.txt", true},
		{"deep traversal blocked", "subdir/../../escape.txt", true},
		{"new nested dirs allowed", "a/b/c/new.go", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tool.ValidatePath(root, tt.rel)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error for %q, got path %q", tt.rel, got)
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error for %q: %v", tt.rel, err)
				return
			}
			if !filepath.IsAbs(got) {
				t.Errorf("expected absolute path, got %q", got)
			}
		})
	}
}

func TestValidatePath_SymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	// Create a symlink inside root that points outside.
	link := filepath.Join(root, "escape_link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlinks not supported")
	}

	_, err := tool.ValidatePath(root, "escape_link/secret.txt")
	if err == nil {
		t.Error("expected error for symlink escape, got nil")
	}
}
