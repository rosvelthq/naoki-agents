package kata

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestTaskIOCreator_createsFiles(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	r := &Runtime{cfg: Config{LogsDir: base}}
	cr, err := r.taskIOCreator("c1")
	if err != nil {
		t.Fatal(err)
	}
	stdout := filepath.Join(base, "c1", "stdout")
	if _, err := os.Stat(stdout); err != nil {
		t.Fatalf("stat stdout before NewTask: %v", err)
	}
	iox, err := cr("task-1")
	if err != nil {
		t.Fatal(err)
	}
	defer iox.Close()
}

func TestLogs_readsWrittenFiles(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	r := &Runtime{cfg: Config{LogsDir: base}}
	id := "logid"
	dir := filepath.Join(base, id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stdout"), []byte("out\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stderr"), []byte("err\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outR, errR, err := r.Logs(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer outR.Close()
	defer errR.Close()
	b, err := io.ReadAll(outR)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "out\n" {
		t.Fatalf("stdout %q", b)
	}
	b, err = io.ReadAll(errR)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "err\n" {
		t.Fatalf("stderr %q", b)
	}
}
