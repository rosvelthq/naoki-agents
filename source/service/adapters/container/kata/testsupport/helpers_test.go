package testsupport

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"naokiagents/service/adapters/container/kata"
	"naokiagents/service/core/ports/output"
)

func TestNew_UnavailableSocket(t *testing.T) {
	dir := t.TempDir()
	badSock := filepath.Join(dir, "no-containerd.sock")
	_, err := kata.New(context.Background(), kata.Config{
		Address: badSock,
		LogsDir: t.TempDir(),
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, output.ErrRuntimeUnavailable) {
		t.Fatalf("expected ErrRuntimeUnavailable, got %v", err)
	}
}
