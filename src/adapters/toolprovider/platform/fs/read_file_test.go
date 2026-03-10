package fs_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/fs"
)

func TestReadFile(t *testing.T) {
	root := t.TempDir()
	content := "line1\nline2\nline3\nline4\nline5\n"
	if err := os.WriteFile(filepath.Join(root, "test.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	handler := fs.NewReadFileHandler(root)

	t.Run("full file", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"path": "test.txt"})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "line3") {
			t.Errorf("expected line3 in output: %s", out)
		}
	})

	t.Run("with offset and limit", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"path": "test.txt", "offset": 2, "limit": 2})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "line2") || !strings.Contains(out, "line3") {
			t.Errorf("expected lines 2-3: %s", out)
		}
		if strings.Contains(out, "line4") {
			t.Errorf("should not contain line4: %s", out)
		}
	})

	t.Run("traversal blocked", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"path": "../etc/passwd"})
		_, err := handler(context.Background(), args)
		if err == nil {
			t.Error("expected error for traversal")
		}
	})

	t.Run("file not found", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"path": "nope.txt"})
		_, err := handler(context.Background(), args)
		if err == nil {
			t.Error("expected error for missing file")
		}
	})
}
