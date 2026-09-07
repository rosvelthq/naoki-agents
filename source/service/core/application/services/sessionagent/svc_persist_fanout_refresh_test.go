package sessionagent

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output/pod"
)

type remoteURLEnv struct {
	url string
}

func (e *remoteURLEnv) Key() string                     { return "ws" }
func (e *remoteURLEnv) Ref() string { return "ws" }
func (e *remoteURLEnv) Spec() pod.Spec { return pod.Spec{} }
func (e *remoteURLEnv) Status() pod.Status { return pod.StatusActive }
func (e *remoteURLEnv) Disconnect() error                { return nil }
func (e *remoteURLEnv) Exec(_ context.Context, command []string, _ string) (pod.ExecResult, error) {
	joined := strings.Join(command, " ")
	if strings.Contains(joined, "remote get-url origin") {
		return pod.ExecResult{ExitCode: 0, Stdout: e.url + "\n"}, nil
	}
	return pod.ExecResult{ExitCode: 1, Stderr: "unexpected: " + joined}, nil
}

func TestOriginOwnerRepo_ParsesTokenizedRemote(t *testing.T) {
	t.Parallel()
	env := &remoteURLEnv{url: "https://x-access-token:tok@github.com/acme/frontend.git"}
	owner, repo, err := originOwnerRepo(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if owner != "acme" || repo != "frontend" {
		t.Fatalf("got %s/%s", owner, repo)
	}
}

func TestRefreshRemoteURLForEnv_NilWhenWiringIncomplete(t *testing.T) {
	t.Parallel()
	svc := &service{}
	if svc.refreshRemoteURLForEnv("tkt", &remoteURLEnv{url: "https://github.com/a/b.git"}) != nil {
		t.Fatal("expected nil without repos/vcs/envs")
	}
}
