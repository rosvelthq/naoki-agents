package library

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"naokiagents/service/core/application/unit"
)

type seqEnv struct {
	mu    sync.Mutex
	calls int
	resps []unit.Result
	cmds  [][]string
}

func (e *seqEnv) Key() string       { return "seq" }
func (e *seqEnv) Ref() string       { return "seq" }
func (e *seqEnv) Disconnect() error { return nil }

func (e *seqEnv) Exec(_ context.Context, cmd []string, _ string) (unit.Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	i := e.calls
	e.calls++
	e.cmds = append(e.cmds, append([]string(nil), cmd...))
	if i < len(e.resps) {
		return e.resps[i], nil
	}
	return unit.Result{ExitCode: 0}, nil
}

func TestMaterializeRemoteBranch_UsesForceWithLease(t *testing.T) {
	env := &seqEnv{resps: []unit.Result{
		{ExitCode: 0, Stdout: "abc\trefs/heads/naoki/exec/t-1/1\n"},
		{ExitCode: 0},
	}}
	if err := MaterializeRemoteBranch(context.Background(), env, "acme/repo", "naoki/exec/t-1/1", ""); err != nil {
		t.Fatalf("MaterializeRemoteBranch: %v", err)
	}
	if got, want := strings.Join(env.cmds[1], " "), "git -C /workspace push --force-with-lease --set-upstream origin HEAD:naoki/exec/t-1/1"; got != want {
		t.Fatalf("push = %q, want %q", got, want)
	}
}

func TestBootstrapWorkspace_FreshBranch(t *testing.T) {
	env := &seqEnv{resps: []unit.Result{
		{ExitCode: 0},
		{ExitCode: 0, Stdout: ""},
		{ExitCode: 0},
		{ExitCode: 0},
	}}
	if err := BootstrapWorkspace(context.Background(), env, "acme/repo", "main", "https://github.com/acme/repo.git", "naoki/exec/t-1/1", ""); err != nil {
		t.Fatalf("BootstrapWorkspace: %v", err)
	}
	if env.calls != 4 {
		t.Errorf("Exec calls = %d, want 4", env.calls)
	}
}

func TestBootstrapWorkspace_ExistingRemoteBranch(t *testing.T) {
	env := &seqEnv{resps: []unit.Result{
		{ExitCode: 0},
		{ExitCode: 0, Stdout: "abc123\trefs/heads/naoki/exec/t-1/1\n"},
		{ExitCode: 0},
	}}
	if err := BootstrapWorkspace(context.Background(), env, "acme/repo", "main", "https://github.com/acme/repo.git", "naoki/exec/t-1/1", ""); err != nil {
		t.Fatalf("BootstrapWorkspace: %v", err)
	}
	if env.calls != 3 {
		t.Errorf("Exec calls = %d, want 3", env.calls)
	}
}

func TestBootstrapWorkspace_CloneFails(t *testing.T) {
	env := &seqEnv{resps: []unit.Result{
		{ExitCode: 0},
		{ExitCode: 0, Stdout: ""},
		{ExitCode: 128, Stderr: "fatal: repository not found"},
	}}
	err := BootstrapWorkspace(context.Background(), env, "acme/repo", "main", "https://github.com/acme/repo.git", "naoki/exec/t-1/1", "")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "clone") {
		t.Errorf("error %q should mention clone", err.Error())
	}
}

func TestBootstrapWorkspace_ResumesExistingRemoteBranch(t *testing.T) {
	t.Parallel()
	bare := filepath.Join(t.TempDir(), "remote.git")
	ws := filepath.Join(t.TempDir(), "workspace")
	branchName := BranchName("t-1")

	runGitIn := func(repo string, args ...string) string {
		t.Helper()
		cmd := append([]string{"git"}, args...)
		if repo != "" {
			cmd = append([]string{"git", "-C", repo}, args...)
		}
		out, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", cmd[1:], err, out)
		}
		return strings.TrimSpace(string(out))
	}

	runGitIn("", "init", "--bare", bare)

	seed := filepath.Join(t.TempDir(), "seed")
	runGitIn("", "clone", bare, seed)
	runGitIn(seed, "config", "user.email", "test@example.com")
	runGitIn(seed, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(seed, "main.txt"), []byte("main"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(seed, "add", "main.txt")
	runGitIn(seed, "commit", "-m", "main")
	runGitIn(seed, "branch", "-M", "main")
	runGitIn(seed, "checkout", "-b", branchName)
	if err := os.WriteFile(filepath.Join(seed, "remote.txt"), []byte("remote work"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(seed, "add", "remote.txt")
	runGitIn(seed, "commit", "-m", "remote work")
	remoteTip := runGitIn(seed, "rev-parse", "HEAD")
	runGitIn(seed, "push", "origin", "main", branchName)

	env := &localGitEnv{workspace: ws}
	if err := BootstrapWorkspace(context.Background(), env, "acme/repo", "main", bare, branchName, ""); err != nil {
		t.Fatalf("BootstrapWorkspace: %v", err)
	}

	head := runGitIn(ws, "rev-parse", "HEAD")
	if head != remoteTip {
		t.Fatalf("HEAD = %q, want remote tip %q", head, remoteTip)
	}
	if _, err := os.Stat(filepath.Join(ws, "remote.txt")); err != nil {
		t.Fatalf("expected remote.txt from resumed branch: %v", err)
	}
}

type localGitEnv struct {
	workspace string
}

func (e *localGitEnv) Key() string       { return "local" }
func (e *localGitEnv) Ref() string       { return "local" }
func (e *localGitEnv) Disconnect() error { return nil }

func (e *localGitEnv) Exec(_ context.Context, cmd []string, _ string) (unit.Result, error) {
	if len(cmd) >= 3 && cmd[0] == "/bin/sh" && cmd[1] == "-c" {
		script := strings.ReplaceAll(cmd[2], "/workspace", e.workspace)
		out, err := exec.Command(cmd[0], cmd[1], script).CombinedOutput()
		res := unit.Result{Stdout: string(out), Stderr: string(out)}
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				res.ExitCode = exitErr.ExitCode()
				return res, nil
			}
			return res, err
		}
		return res, nil
	}
	if len(cmd) >= 2 && cmd[0] == "git" && cmd[1] == "clone" {
		args := append([]string(nil), cmd[1:]...)
		if len(args) > 0 && args[len(args)-1] == "/workspace" {
			args[len(args)-1] = e.workspace
		}
		out, err := exec.Command(cmd[0], args...).CombinedOutput()
		res := unit.Result{Stdout: string(out), Stderr: string(out)}
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				res.ExitCode = exitErr.ExitCode()
				return res, nil
			}
			return res, err
		}
		return res, nil
	}
	if len(cmd) < 3 || cmd[0] != "git" {
		return unit.Result{}, fmt.Errorf("unexpected command: %v", cmd)
	}
	switch cmd[1] {
	case "ls-remote":
		out, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput()
		res := unit.Result{Stdout: string(out), Stderr: string(out)}
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				res.ExitCode = exitErr.ExitCode()
				return res, nil
			}
			return res, err
		}
		return res, nil
	case "-C":
		cmd[2] = e.workspace
	}
	out, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput()
	res := unit.Result{Stdout: string(out), Stderr: string(out)}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
			return res, nil
		}
		return res, err
	}
	return res, nil
}

func TestBranchName(t *testing.T) {
	if got := BranchName("abc-123"); got != "naoki/exec/abc-123/1" {
		t.Errorf("got %q", got)
	}
}
