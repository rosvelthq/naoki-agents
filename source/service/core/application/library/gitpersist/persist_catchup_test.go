package gitpersist

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
)

type persistGitEnv struct {
	workspace string
	bare      string
	sawMerge  bool
}

func (e *persistGitEnv) Key() string       { return "ws" }
func (e *persistGitEnv) Ref() string       { return "ws" }
func (e *persistGitEnv) Disconnect() error { return nil }

func (e *persistGitEnv) Exec(_ context.Context, argv []string, _ string) (unit.Result, error) {
	if len(argv) >= 3 && argv[0] == "sh" && argv[1] == "-c" {
		script := strings.ReplaceAll(argv[2], agentlooptools.WorkspacePath, e.workspace)
		out, err := exec.Command(argv[0], argv[1], script).CombinedOutput()
		return persistGitResult(out, err)
	}
	if len(argv) >= 2 && argv[0] == "cat" {
		path := strings.ReplaceAll(argv[1], agentlooptools.WorkspacePath, e.workspace)
		out, err := exec.Command("cat", path).CombinedOutput()
		return persistGitResult(out, err)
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
	for i := range args {
		if args[i] == "merge" && i+1 < len(args) && args[i+1] != "--abort" {
			e.sawMerge = true
		}
	}
	out, err := exec.Command("git", args...).CombinedOutput()
	return persistGitResult(out, err)
}

func persistGitResult(out []byte, err error) (unit.Result, error) {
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

func persistGit(t *testing.T, dir string, args ...string) string {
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

func TestPersist_CatchUpRemoteNonConflicting(t *testing.T) {
	bare, workspace, branch := persistBranchRepos(t, false)
	remoteTipBefore := persistGit(t, bare, "rev-parse", branch)
	if err := os.WriteFile(filepath.Join(workspace, "local.txt"), []byte("local work"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &persistGitEnv{workspace: workspace, bare: bare}

	res, err := Persist(context.Background(), env, Options{Force: true, Message: "turn commit"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pushed || !res.Committed {
		t.Fatalf("res = %+v", res)
	}
	if !env.sawMerge {
		t.Fatal("expected merge before push when remote moved")
	}

	remoteTipAfter := persistGit(t, bare, "rev-parse", branch)
	if remoteTipAfter == remoteTipBefore {
		t.Fatal("remote branch should advance")
	}
	turnSHA := persistGit(t, workspace, "rev-parse", "HEAD")
	cmd := exec.Command("git", "-C", bare, "merge-base", "--is-ancestor", remoteTipBefore, turnSHA)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("remote prior tip should be in pushed history: %v\n%s", err, out)
	}
}

func TestPersist_CatchUpRemoteConflict(t *testing.T) {
	bare, workspace, branch := persistBranchRepos(t, true)
	remoteTipBefore := persistGit(t, bare, "rev-parse", branch)
	if err := os.WriteFile(filepath.Join(workspace, "conflict.txt"), []byte("workspace"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &persistGitEnv{workspace: workspace, bare: bare}

	res, err := Persist(context.Background(), env, Options{Force: true, Message: "turn commit"})
	if err == nil {
		t.Fatal("expected conflict error")
	}
	want := "remote branch " + branch + " has changes that conflict with this turn's work (conflict.txt)"
	if err.Error() != want {
		t.Fatalf("err = %q want %q", err.Error(), want)
	}
	if res.PushStderr != want {
		t.Fatalf("PushStderr = %q", res.PushStderr)
	}
	if res.Pushed {
		t.Fatalf("must not push on conflict: %+v", res)
	}
	if persistGit(t, bare, "rev-parse", branch) != remoteTipBefore {
		t.Fatal("remote branch must be unchanged")
	}
	if persistGit(t, workspace, "status", "--porcelain") != "" {
		t.Fatal("workspace must not be left in merge state")
	}
}

func TestPersist_CatchUpRemoteUnchangedNoMerge(t *testing.T) {
	bare, workspace, _ := persistNoRemoteMoveRepos(t)
	if err := os.WriteFile(filepath.Join(workspace, "local.txt"), []byte("only local"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &persistGitEnv{workspace: workspace, bare: bare}

	res, err := Persist(context.Background(), env, Options{Force: true, Message: "solo"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pushed || env.sawMerge {
		t.Fatalf("pushed=%v sawMerge=%v", res.Pushed, env.sawMerge)
	}
}

func TestPersist_CatchUpMissingRemoteBranchCreatesOnPush(t *testing.T) {
	bare := filepath.Join(t.TempDir(), "remote.git")
	workspace := filepath.Join(t.TempDir(), "workspace")
	branch := "naoki/exec/new-branch"
	persistGit(t, "", "init", "--bare", bare)
	seed := filepath.Join(t.TempDir(), "seed")
	persistGit(t, "", "clone", bare, seed)
	persistGit(t, seed, "config", "user.email", "test@example.com")
	persistGit(t, seed, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(seed, "readme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	persistGit(t, seed, "add", "readme.txt")
	persistGit(t, seed, "commit", "-m", "main")
	persistGit(t, seed, "branch", "-M", "main")
	persistGit(t, seed, "push", "-u", "origin", "main")
	// Explicit branch: a bare repo's default HEAD depends on the machine's git
	// config (master on CI), and cloning it would leave nothing checked out.
	persistGit(t, "", "clone", "--branch", "main", bare, workspace)
	persistGit(t, workspace, "config", "user.email", "test@example.com")
	persistGit(t, workspace, "config", "user.name", "test")
	persistGit(t, workspace, "checkout", "-b", branch)
	if err := os.WriteFile(filepath.Join(workspace, "work.txt"), []byte("w"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := &persistGitEnv{workspace: workspace, bare: bare}
	res, err := Persist(context.Background(), env, Options{Force: true, Message: "first push"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pushed {
		t.Fatalf("res = %+v", res)
	}
	refs := persistGit(t, bare, "show-ref")
	if !strings.Contains(refs, "refs/heads/"+branch) {
		t.Fatalf("remote branch should exist after push; refs:\n%s", refs)
	}
}

func persistBranchRepos(t *testing.T, conflict bool) (bare, workspace, branch string) {
	t.Helper()
	bare, workspace, branch = persistBranchReposBase(t, conflict)
	persistAdvanceRemoteBranch(t, bare, branch, conflict)
	return bare, workspace, branch
}

func persistNoRemoteMoveRepos(t *testing.T) (bare, workspace, branch string) {
	t.Helper()
	return persistBranchReposBase(t, false)
}

func persistBranchReposBase(t *testing.T, conflict bool) (bare, workspace, branch string) {
	t.Helper()
	bare = filepath.Join(t.TempDir(), "remote.git")
	workspace = filepath.Join(t.TempDir(), "workspace")
	branch = "naoki/exec/ticket-1/1"
	persistGit(t, "", "init", "--bare", bare)
	seed := filepath.Join(t.TempDir(), "seed")
	persistGit(t, "", "clone", bare, seed)
	persistGit(t, seed, "config", "user.email", "test@example.com")
	persistGit(t, seed, "config", "user.name", "test")
	name := "shared.txt"
	if conflict {
		name = "conflict.txt"
	}
	if err := os.WriteFile(filepath.Join(seed, name), []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	persistGit(t, seed, "add", name)
	persistGit(t, seed, "commit", "-m", "base")
	persistGit(t, seed, "branch", "-M", "main")
	persistGit(t, seed, "checkout", "-b", branch)
	if conflict {
		if err := os.WriteFile(filepath.Join(seed, name), []byte("branch"), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if err := os.WriteFile(filepath.Join(seed, "feature.txt"), []byte("feature"), 0o644); err != nil {
		t.Fatal(err)
	}
	if conflict {
		persistGit(t, seed, "add", name)
	} else {
		persistGit(t, seed, "add", "feature.txt")
	}
	persistGit(t, seed, "commit", "-m", "branch tip")
	persistGit(t, seed, "push", "origin", branch)
	persistGit(t, "", "clone", "--branch", branch, bare, workspace)
	persistGit(t, workspace, "config", "user.email", "test@example.com")
	persistGit(t, workspace, "config", "user.name", "test")
	return bare, workspace, branch
}

func persistAdvanceRemoteBranch(t *testing.T, bare, branch string, conflict bool) {
	t.Helper()
	name := "shared.txt"
	if conflict {
		name = "conflict.txt"
	}
	mover := filepath.Join(t.TempDir(), "mover")
	persistGit(t, "", "clone", "--branch", branch, bare, mover)
	persistGit(t, mover, "config", "user.email", "test@example.com")
	persistGit(t, mover, "config", "user.name", "test")
	if conflict {
		if err := os.WriteFile(filepath.Join(mover, name), []byte("remote"), 0o644); err != nil {
			t.Fatal(err)
		}
		persistGit(t, mover, "add", name)
	} else {
		if err := os.WriteFile(filepath.Join(mover, "remote-only.txt"), []byte("remote"), 0o644); err != nil {
			t.Fatal(err)
		}
		persistGit(t, mover, "add", "remote-only.txt")
	}
	persistGit(t, mover, "commit", "-m", "remote advance")
	persistGit(t, mover, "push", "origin", branch)
}

// Production workspaces are shallow clones (--depth=1). The remote moving by a
// merge of main (what the publish sync does) must still be caught up.
func TestPersist_CatchUpShallowCloneAfterMainWasMergedRemotely(t *testing.T) {
	bare, _, branch := persistBranchReposBase(t, false)
	workspace := filepath.Join(t.TempDir(), "shallow")
	persistGit(t, "", "clone", "--depth=1", "--branch", branch, "file://"+bare, workspace)
	persistGit(t, workspace, "config", "user.email", "test@example.com")
	persistGit(t, workspace, "config", "user.name", "test")

	// Elsewhere: main gets two commits and is merged into the work branch.
	other := filepath.Join(t.TempDir(), "other")
	persistGit(t, "", "clone", bare, other)
	persistGit(t, other, "config", "user.email", "test@example.com")
	persistGit(t, other, "config", "user.name", "test")
	// The helper only pushed the work branch; main is its parent commit.
	persistGit(t, other, "checkout", "-b", "main", "origin/"+branch+"~1")
	for i, f := range []string{"main1.txt", "main2.txt"} {
		if err := os.WriteFile(filepath.Join(other, f), []byte(fmt.Sprint(i)), 0o644); err != nil {
			t.Fatal(err)
		}
		persistGit(t, other, "add", f)
		persistGit(t, other, "commit", "-m", "main "+f)
	}
	persistGit(t, other, "push", "origin", "main")
	persistGit(t, other, "checkout", "-b", "work", "origin/"+branch)
	persistGit(t, other, "merge", "--no-edit", "main")
	persistGit(t, other, "push", "origin", "work:"+branch)
	mergedTip := persistGit(t, bare, "rev-parse", branch)

	if err := os.WriteFile(filepath.Join(workspace, "turn.txt"), []byte("turn"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Persist(context.Background(), &persistGitEnv{workspace: workspace, bare: bare}, Options{Force: true, Message: "turn commit"})
	if err != nil {
		t.Fatalf("persist: %v (res %+v)", err, res)
	}
	if !res.Pushed {
		t.Fatalf("res = %+v, want pushed", res)
	}
	tip := persistGit(t, bare, "rev-parse", branch)
	if out, err := exec.Command("git", "-C", bare, "merge-base", "--is-ancestor", mergedTip, tip).CombinedOutput(); err != nil {
		t.Fatalf("the remote merge of main was lost: %v\n%s", err, out)
	}
	if out := persistGit(t, bare, "show", tip+":turn.txt"); out != "turn" {
		t.Fatalf("turn work missing on remote: %q", out)
	}
}
