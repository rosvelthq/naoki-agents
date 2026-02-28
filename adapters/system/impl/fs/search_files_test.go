package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchFiles_PureGo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("hello world\nnope\nhello again\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res := searchFiles(map[string]interface{}{
		"pattern": "hello", "path": dir,
	})
	if !res.Success {
		t.Fatalf("search_files failed: %s", res.Output)
	}
	if res.Output == "" || res.Output == "no matches found" {
		t.Errorf("expected matches, got %q", res.Output)
	}
}

func TestSearchFiles_InvalidRegex(t *testing.T) {
	res := searchFiles(map[string]interface{}{
		"pattern": "[invalid", "path": ".",
	})
	if res.Success {
		t.Fatal("expected failure for invalid regex")
	}
}
