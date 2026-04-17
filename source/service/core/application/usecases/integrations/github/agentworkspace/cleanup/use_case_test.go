package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"naokiagents/service/core/application/usecases/integrations/github/agentworkspace/workspacepath"
)

func TestExecute_RemovesWorkspace(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "task-1")
	if err := os.MkdirAll(ws, 0o700); err != nil {
		t.Fatal(err)
	}
	uc := NewUseCase(root)
	if _, err := uc.Execute(context.Background(), Command{WorkspacePath: ws}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if _, err := os.Stat(ws); !os.IsNotExist(err) {
		t.Errorf("workspace not removed: %v", err)
	}
}

func TestExecute_RejectsPathOutsideRoot(t *testing.T) {
	uc := NewUseCase(t.TempDir())
	_, err := uc.Execute(context.Background(), Command{WorkspacePath: t.TempDir()})
	if !errors.Is(err, workspacepath.ErrInvalidPath) {
		t.Errorf("expected ErrInvalidPath, got %v", err)
	}
}
