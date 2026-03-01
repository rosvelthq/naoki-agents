package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditFile_SingleReplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("foo bar foo"), 0644); err != nil {
		t.Fatal(err)
	}
	res := editFile(map[string]interface{}{
		"path": path, "old_string": "bar", "new_string": "baz",
	})
	if !res.Success {
		t.Fatalf("edit_file failed: %s", res.Output)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "foo baz foo" {
		t.Errorf("got %q", string(data))
	}
}

func TestEditFile_ReplaceAll(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("x x x"), 0644); err != nil {
		t.Fatal(err)
	}
	res := editFile(map[string]interface{}{
		"path": path, "old_string": "x", "new_string": "y", "replace_all": true,
	})
	if !res.Success {
		t.Fatalf("edit_file failed: %s", res.Output)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "y y y" {
		t.Errorf("got %q", string(data))
	}
}

func TestEditFile_AmbiguousWithoutReplaceAll(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("same\nsame\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res := editFile(map[string]interface{}{
		"path": path, "old_string": "same", "new_string": "x",
	})
	if res.Success {
		t.Fatal("expected failure for ambiguous old_string")
	}
}

func TestEditFile_OldStringNotFound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	_ = os.WriteFile(path, []byte("hello"), 0644)
	res := editFile(map[string]interface{}{
		"path": path, "old_string": "xyz", "new_string": "a",
	})
	if res.Success {
		t.Fatal("expected failure when old_string not found")
	}
}
