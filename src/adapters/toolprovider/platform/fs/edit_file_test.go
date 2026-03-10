package fs_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"naokiagents/adapters/toolprovider/platform/fs"
)

func TestEditFile(t *testing.T) {
	root := t.TempDir()
	handler := fs.NewEditFileHandler(root)

	t.Run("replace text", func(t *testing.T) {
		path := filepath.Join(root, "edit.txt")
		os.WriteFile(path, []byte("hello world"), 0o644)

		args, _ := json.Marshal(map[string]any{"path": "edit.txt", "old_text": "world", "new_text": "go"})
		_, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}

		data, _ := os.ReadFile(path)
		if string(data) != "hello go" {
			t.Errorf("got %q", data)
		}
	})

	t.Run("text not found", func(t *testing.T) {
		path := filepath.Join(root, "edit2.txt")
		os.WriteFile(path, []byte("foo"), 0o644)

		args, _ := json.Marshal(map[string]any{"path": "edit2.txt", "old_text": "bar", "new_text": "baz"})
		_, err := handler(context.Background(), args)
		if err == nil {
			t.Error("expected error when old_text not found")
		}
	})
}
