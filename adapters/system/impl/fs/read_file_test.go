package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadFile_FullFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	const content = "line1\nline2\nline3\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	res := readFile(map[string]interface{}{"path": path})
	if !res.Success {
		t.Fatalf("read_file failed: %s", res.Output)
	}
	if res.Output != content {
		t.Errorf("got %q", res.Output)
	}
}

func TestReadFile_LineRange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("a\nb\nc\nd\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res := readFile(map[string]interface{}{
		"path": path, "start_line": 2, "end_line": 3,
	})
	if !res.Success {
		t.Fatalf("read_file failed: %s", res.Output)
	}
	if res.Output != "b\nc" {
		t.Errorf("got %q", res.Output)
	}
}

func TestReadFile_NotFound(t *testing.T) {
	res := readFile(map[string]interface{}{"path": "/nonexistent/file.txt"})
	if res.Success {
		t.Fatal("expected failure")
	}
	if res.Output == "" {
		t.Error("expected error message")
	}
}
