package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListDirectory(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte(""), 0644)
	_ = os.Mkdir(filepath.Join(dir, "sub"), 0755)
	res := listDirectory(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("list_directory failed: %s", res.Output)
	}
	if res.Output == "" {
		t.Error("expected some output")
	}
}
