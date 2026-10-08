package sessionagent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
)

func TestSyncWorkspaceBase_CleanBehindMergesAndPushes(t *testing.T) {
	bare, workspace, branch := syncBehindRepos(t)
	env := &syncGitEnv{workspace: workspace}

	(&service{}).syncWorkspaceBase(context.Background(), "ticket-1", "app", env, map[string]string{"acme/repo": "main"})

	mainTip := syncGit(t, bare, "rev-parse", "main")
	headTip := syncGit(t, bare, "rev-parse", branch)
	cmd := exec.Command("git", "-C", bare, "merge-base", "--is-ancestor", mainTip, headTip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("main should be merged into branch: %v\n%s", err, out)
	}
}

func TestSyncWorkspaceBase_DirtyTreeIsUntouched(t *testing.T) {
	_, workspace, _ := syncBehindRepos(t)
	if err := os.WriteFile(filepath.Join(workspace, "uncommitted.txt"), []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &syncGitEnv{workspace: workspace}

	(&service{}).syncWorkspaceBase(context.Background(), "ticket-1", "app", env, map[string]string{"acme/repo": "main"})

	if env.sawMerge {
		t.Fatal("dirty workspace must not run git merge")
	}
}

func TestSyncWorkspaceBase_ConflictAbortsAndReturns(t *testing.T) {
	_, workspace, _ := syncConflictRepos(t)
	env := &syncGitEnv{workspace: workspace}

	(&service{}).syncWorkspaceBase(context.Background(), "ticket-1", "app", env, map[string]string{"acme/repo": "main"})

	if !env.sawMerge || !env.sawAbort {
		t.Fatalf("conflict should merge then abort: merge=%v abort=%v", env.sawMerge, env.sawAbort)
	}
	if syncGit(t, workspace, "status", "--porcelain") != "" {
		t.Fatalf("workspace was left dirty after conflict")
	}
}

func TestSyncBaseBeforeTurn_NoWorkspacesIsNoop(t *testing.T) {
	(&service{}).syncBaseBeforeTurn(context.Background(), interfaces.SessionAgentTurnRequest{})
}

type syncGitEnv struct {
	workspace string
	sawMerge  bool
	sawAbort  bool
}

func (e *syncGitEnv) Exec(_ context.Context, argv []string, _ string) (unit.Result, error) {
	if len(argv) >= 3 && argv[0] == "sh" && argv[1] == "-c" {
		script := strings.ReplaceAll(argv[2], agentlooptools.WorkspacePath, e.workspace)
		out, err := exec.Command(argv[0], argv[1], script).CombinedOutput()
		return syncResult(out, err)
	}
	if len(argv) < 2 || argv[0] != "git" {
		return unit.Result{}, fmt.Errorf("unexpected command: %v", argv)
	}
	args := append([]string(nil), argv[1:]...)
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-C" {
			args[i+1] = e.workspace
		}
	}
	// The test remote is a local bare repo; report the GitHub URL the
	// workspace would carry so the repository link lookup matches.
	if len(args) >= 4 && args[2] == "remote" && args[3] == "get-url" {
		return unit.Result{Stdout: "https://github.com/acme/repo.git\n"}, nil
	}
	for i := range args {
		if args[i] == "merge" {
			e.sawMerge = true
			if i+1 < len(args) && args[i+1] == "--abort" {
				e.sawAbort = true
			}
		}
	}
	out, err := exec.Command("git", args...).CombinedOutput()
	return syncResult(out, err)
}

func syncResult(out []byte, err error) (unit.Result, error) {
	res := unit.Result{Stdout: string(out), Stderr: string(out)}
	if err == nil {
		return res, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		res.ExitCode = exitErr.ExitCode()
		return res, nil
	}
	return res, err
}

func syncBehindRepos(t *testing.T) (bare, workspace, branch string) {
	t.Helper()
	bare, workspace, branch = syncRepoSetup(t, false)
	return bare, workspace, branch
}

func syncConflictRepos(t *testing.T) (bare, workspace, branch string) {
	t.Helper()
	bare, workspace, branch = syncRepoSetup(t, true)
	return bare, workspace, branch
}

func syncRepoSetup(t *testing.T, conflict bool) (bare, workspace, branch string) {
	t.Helper()
	bare = filepath.Join(t.TempDir(), "remote.git")
	workspace = filepath.Join(t.TempDir(), "workspace")
	branch = "naoki/exec/ticket-1/1"
	syncGit(t, "", "init", "--bare", bare)
	seed := filepath.Join(t.TempDir(), "seed")
	syncGit(t, "", "clone", bare, seed)
	syncGit(t, seed, "config", "user.email", "test@example.com")
	syncGit(t, seed, "config", "user.name", "test")
	name := "base.txt"
	if conflict {
		name = "conflict.txt"
	}
	if err := os.WriteFile(filepath.Join(seed, name), []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	syncGit(t, seed, "add", name)
	syncGit(t, seed, "commit", "-m", "base")
	syncGit(t, seed, "branch", "-M", "main")
	syncGit(t, seed, "checkout", "-b", branch)
	if conflict {
		if err := os.WriteFile(filepath.Join(seed, name), []byte("feature"), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if err := os.WriteFile(filepath.Join(seed, "feature.txt"), []byte("feature"), 0o644); err != nil {
		t.Fatal(err)
	}
	if conflict {
		syncGit(t, seed, "add", name)
	} else {
		syncGit(t, seed, "add", "feature.txt")
	}
	syncGit(t, seed, "commit", "-m", "feature")
	syncGit(t, seed, "push", "origin", "main", branch)
	syncGit(t, seed, "checkout", "main")
	if err := os.WriteFile(filepath.Join(seed, name), []byte("main"), 0o644); err != nil {
		t.Fatal(err)
	}
	syncGit(t, seed, "add", name)
	syncGit(t, seed, "commit", "-m", "main advance")
	syncGit(t, seed, "push", "origin", "main")
	syncGit(t, "", "clone", "--branch", branch, bare, workspace)
	syncGit(t, workspace, "config", "user.email", "test@example.com")
	syncGit(t, workspace, "config", "user.name", "test")
	return bare, workspace, branch
}

func syncGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	argv := args
	if dir != "" {
		argv = append([]string{"-C", dir}, args...)
	}
	out, err := exec.Command("git", argv...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
