package prepare

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/integrations/github/agentworkspace/workspacepath"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/ports/output"
)

func TestExecute_ClonesAndChecksOutBranch(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	prov := &testutil.MockVCSProvider{
		InstallationCloneURLFn: func(_ context.Context, owner, repo string) (string, error) {
			return "https://x-access-token:TOKEN@github.com/" + owner + "/" + repo + ".git", nil
		},
	}
	git := &testutil.MockGitWorkspace{
		CloneFn:    func(context.Context, string, string, string) error { return nil },
		CheckoutFn: func(context.Context, string, string) error { return nil },
	}
	reg := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return prov, nil },
	}
	uc := NewUseCase(reg, git, root)

	resp, err := uc.Execute(ctx, Command{
		InstallationID: "42",
		Owner:          "org",
		Repo:           "repo",
		BaseBranch:     "main",
		NewBranch:      "feat/x",
		TaskID:         "task-1",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	absWant, _ := filepath.Abs(filepath.Join(root, "task-1"))
	if resp.WorkspacePath != absWant {
		t.Errorf("path = %q, want %q", resp.WorkspacePath, absWant)
	}
	if !reflect.DeepEqual(git.Calls, []string{"clone", "checkout"}) {
		t.Errorf("calls = %v, want [clone checkout]", git.Calls)
	}
}

func TestExecute_RejectsBadTaskID(t *testing.T) {
	uc := NewUseCase(&testutil.MockVCSProviderRegistry{}, &testutil.MockGitWorkspace{}, t.TempDir())
	_, err := uc.Execute(context.Background(), Command{
		InstallationID: "1", Owner: "o", Repo: "r", BaseBranch: "main", NewBranch: "x",
		TaskID: "../escape",
	})
	if err == nil || !strings.Contains(err.Error(), "invalid task id") {
		t.Errorf("expected invalid task id error, got %v", err)
	}
}

func TestExecute_MissingFields(t *testing.T) {
	uc := NewUseCase(&testutil.MockVCSProviderRegistry{}, &testutil.MockGitWorkspace{}, t.TempDir())
	_, err := uc.Execute(context.Background(), Command{TaskID: "task-1"})
	if err == nil {
		t.Fatal("expected validation error")
	}
	// Sanity: ErrInvalidPath is the wrong error here (path helper is not even
	// reached) — confirm we're failing at the front-door validation.
	if errors.Is(err, workspacepath.ErrInvalidPath) {
		t.Errorf("unexpected ErrInvalidPath: %v", err)
	}
}
