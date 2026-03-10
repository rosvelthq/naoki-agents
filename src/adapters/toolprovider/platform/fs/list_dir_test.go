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

func TestListDir(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(root, "subdir"), 0o755)

	handler := fs.NewListDirHandler(root)

	args, _ := json.Marshal(map[string]any{})
	out, err := handler(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out, "file.txt") {
		t.Errorf("expected file.txt: %s", out)
	}
	if !strings.Contains(out, "subdir/") {
		t.Errorf("expected subdir/: %s", out)
	}
}
