package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindFiles_RecursiveGlob(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "a", "b"), 0755)
	_ = os.WriteFile(filepath.Join(dir, "x.go"), []byte(""), 0644)
	_ = os.WriteFile(filepath.Join(dir, "a", "y.go"), []byte(""), 0644)
	_ = os.WriteFile(filepath.Join(dir, "a", "b", "z.go"), []byte(""), 0644)
	res := findFiles(map[string]interface{}{
		"pattern": "**/*.go", "path": dir,
	})
	if !res.Success {
		t.Fatalf("find_files failed: %s", res.Output)
	}
	if res.Output == "" || res.Output == "no files matching \"**/*.go\"" {
		t.Errorf("expected matches, got %q", res.Output)
	}
}

func TestFindFiles_NoMatch(t *testing.T) {
	dir := t.TempDir()
	res := findFiles(map[string]interface{}{
		"pattern": "**/*.nonexistent", "path": dir,
	})
	if !res.Success {
		t.Fatalf("find_files should succeed with message: %s", res.Output)
	}
	if res.Output != "no files matching \"**/*.nonexistent\"" {
		t.Errorf("got %q", res.Output)
	}
}
