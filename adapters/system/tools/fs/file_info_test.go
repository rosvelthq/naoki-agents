package fs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileInfo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	_ = os.WriteFile(path, []byte("abc"), 0644)
	res := fileInfo(map[string]interface{}{"path": path})
	if !res.Success {
		t.Fatalf("file_info failed: %s", res.Output)
	}
	if res.Output == "" {
		t.Error("expected metadata output")
	}
	if !strings.Contains(res.Output, "f.txt") || !strings.Contains(res.Output, "3") {
		t.Errorf("unexpected output: %s", res.Output)
	}
}

func TestFileInfo_NotFound(t *testing.T) {
	res := fileInfo(map[string]interface{}{"path": "/nonexistent"})
	if res.Success {
		t.Fatal("expected failure")
	}
}
