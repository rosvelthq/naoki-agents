package fs_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"naokiagents/adapters/toolprovider/platform/fs"
)

func TestWriteFile(t *testing.T) {
	root := t.TempDir()
	handler := fs.NewWriteFileHandler(root)

	t.Run("create file", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"path": "new.txt", "content": "hello"})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if out == "" {
			t.Error("expected non-empty output")
		}

		data, _ := os.ReadFile(filepath.Join(root, "new.txt"))
		if string(data) != "hello" {
			t.Errorf("got %q, want %q", data, "hello")
		}
	})

	t.Run("creates parent dirs", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"path": "a/b/c.txt", "content": "deep"})
		_, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}

		data, _ := os.ReadFile(filepath.Join(root, "a/b/c.txt"))
		if string(data) != "deep" {
			t.Errorf("got %q, want %q", data, "deep")
		}
	})

	t.Run("traversal blocked", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"path": "../escape.txt", "content": "bad"})
		_, err := handler(context.Background(), args)
		if err == nil {
			t.Error("expected error for traversal")
		}
	})
}
