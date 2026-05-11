package push

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/ports/output"
)

func TestExecute_RefreshesRemoteBeforePushing(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "task-1")
	prov := &testutil.MockVCSProvider{
		InstallationCloneURLFn: func(_ context.Context, o, r string) (string, error) {
			return "https://x-access-token:FRESH@github.com/" + o + "/" + r + ".git", nil
		},
	}
	reg := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return prov, nil },
	}
	var gotURL string
	git := &testutil.MockGitWorkspace{
		SetRemoteURLFn: func(_ context.Context, _ string, url string) error {
			gotURL = url
			return nil
		},
		PushFn: func(context.Context, string, string) error { return nil },
	}
	uc := NewUseCase(reg, git, root)
	if _, err := uc.Execute(context.Background(), Command{
		WorkspacePath:  ws,
		InstallationID: "42",
		Owner:          "org",
		Repo:           "repo",
		Branch:         "feat/x",
	}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(gotURL, "FRESH") {
		t.Errorf("remote URL not refreshed: %q", gotURL)
	}
	if !reflect.DeepEqual(git.Calls, []string{"set-remote-url", "push"}) {
		t.Errorf("calls = %v", git.Calls)
	}
}
