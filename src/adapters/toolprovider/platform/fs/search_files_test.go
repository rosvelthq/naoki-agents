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

func TestSearchFiles(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.go"), []byte("func main() {}\nfunc helper() {}"), 0o644)
	os.WriteFile(filepath.Join(root, "b.txt"), []byte("no match here"), 0o644)

	handler := fs.NewSearchFilesHandler(root)

	t.Run("basic search", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"pattern": "func.*main"})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "a.go:1:") {
			t.Errorf("expected match in a.go: %s", out)
		}
	})

	t.Run("with include filter", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"pattern": "func", "include": "*.go"})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "b.txt") {
			t.Errorf("should not match b.txt: %s", out)
		}
	})

	t.Run("no matches", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"pattern": "zzzznotfound"})
		out, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "No matches") {
			t.Errorf("expected no matches message: %s", out)
		}
	})
}
