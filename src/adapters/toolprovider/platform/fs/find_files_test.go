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

func TestFindFiles(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "main.go"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "readme.md"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	os.WriteFile(filepath.Join(root, "sub", "util.go"), []byte("x"), 0o644)

	handler := fs.NewFindFilesHandler(root)

	t.Run("find go files", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"pattern": "*.go"})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "main.go") || !strings.Contains(out, "util.go") {
			t.Errorf("expected go files: %s", out)
		}
		if strings.Contains(out, "readme.md") {
			t.Errorf("should not include readme.md: %s", out)
		}
	})

	t.Run("no matches", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"pattern": "*.xyz"})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "No files found") {
			t.Errorf("expected no files message: %s", out)
		}
	})
}
