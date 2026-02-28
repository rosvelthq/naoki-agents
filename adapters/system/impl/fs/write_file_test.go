package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFile_CreatesParents(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "b", "f.txt")
	res := writeFile(map[string]interface{}{
		"path": path, "content": "hello",
	})
	if !res.Success {
		t.Fatalf("write_file failed: %s", res.Output)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Errorf("got %q", string(data))
	}
}

func TestWriteFile_Overwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	_ = os.WriteFile(path, []byte("old"), 0644)
	res := writeFile(map[string]interface{}{
		"path": path, "content": "new",
	})
	if !res.Success {
		t.Fatalf("write_file failed: %s", res.Output)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "new" {
		t.Errorf("got %q", string(data))
	}
}
