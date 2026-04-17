package commit

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"naokiagents/service/core/application/usecases/integrations/github/agentworkspace/workspacepath"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestExecute_NoChangesReturnsSentinel(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "task-1")
	git := &testutil.MockGitWorkspace{
		StageAllFn:   func(context.Context, string) error { return nil },
		HasChangesFn: func(context.Context, string) (bool, error) { return false, nil },
	}
	uc := NewUseCase(git, root)
	_, err := uc.Execute(context.Background(), Command{WorkspacePath: ws, Message: "x"})
	if !errors.Is(err, ErrNothingToCommit) {
		t.Fatalf("expected ErrNothingToCommit, got %v", err)
	}
}

func TestExecute_HappyPathReturnsSHA(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "task-1")
	git := &testutil.MockGitWorkspace{
		StageAllFn:   func(context.Context, string) error { return nil },
		HasChangesFn: func(context.Context, string) (bool, error) { return true, nil },
		CommitFn:     func(context.Context, string, string) (string, error) { return "deadbeef", nil },
	}
	uc := NewUseCase(git, root)
	resp, err := uc.Execute(context.Background(), Command{WorkspacePath: ws, Message: "x"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.SHA != "deadbeef" {
		t.Errorf("sha = %q", resp.SHA)
	}
}

func TestExecute_RejectsPathOutsideRoot(t *testing.T) {
	root := t.TempDir()
	uc := NewUseCase(&testutil.MockGitWorkspace{}, root)
	_, err := uc.Execute(context.Background(), Command{
		WorkspacePath: filepath.Join(t.TempDir(), "other"),
		Message:       "x",
	})
	if !errors.Is(err, workspacepath.ErrInvalidPath) {
		t.Errorf("expected ErrInvalidPath, got %v", err)
	}
}
