package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	_ = os.WriteFile(path, []byte("x"), 0644)
	res := deleteFile(map[string]interface{}{"path": path})
	if !res.Success {
		t.Fatalf("delete_file failed: %s", res.Output)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("file should be deleted")
	}
}

func TestDeleteFile_NotFound(t *testing.T) {
	res := deleteFile(map[string]interface{}{"path": "/nonexistent"})
	if res.Success {
		t.Fatal("expected failure")
	}
}
