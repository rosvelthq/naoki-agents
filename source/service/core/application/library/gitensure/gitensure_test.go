package gitensure

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output/pod"
)

type tipMap map[string]*vcs.Commit

func (m tipMap) GetLatestCommit(_ context.Context, _, _, branch string) (*vcs.Commit, error) {
	c, ok := m[branch]
	if !ok || c == nil {
		return nil, fmt.Errorf("no tip for %s", branch)
	}
	return c, nil
}

type tipComparer struct {
	tipMap
	ahead, behind int
	err           error
}

func (c tipComparer) CompareBranches(context.Context, string, string, string, string) (int, int, error) {
	return c.ahead, c.behind, c.err
}

func TestDetectRemote_UpToDateEqualTips(t *testing.T) {
	t.Parallel()
	tips := tipMap{
		"main":             {SHA: "aaa"},
		"naoki/exec/t-1/1": {SHA: "aaa"},
	}
	got, err := DetectRemote(context.Background(), tips, "acme", "repo", "main", "naoki/exec/t-1/1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.UpToDate || got.Code != CodeOK {
		t.Fatalf("got %+v", got)
	}
}

func TestDetectRemote_BehindWithoutComparer(t *testing.T) {
	t.Parallel()
	tips := tipMap{
		"main":             {SHA: "bbb"},
		"naoki/exec/t-1/1": {SHA: "aaa"},
	}
	got, err := DetectRemote(context.Background(), tips, "acme", "repo", "main", "naoki/exec/t-1/1")
	if err != nil {
		t.Fatal(err)
	}
	if got.UpToDate || got.Code != CodeBranchBehind || got.CTA == "" {
		t.Fatalf("want behind+CTA, got %+v", got)
	}
	if !strings.Contains(got.CTA, "GIT_SYNC_BASE") {
		t.Fatalf("CTA missing job kind: %q", got.CTA)
	}
}

func TestDetectRemote_BehindWithComparer(t *testing.T) {
	t.Parallel()
	tips := tipComparer{tipMap: tipMap{}, behind: 3}
	got, err := DetectRemote(context.Background(), tips, "acme", "repo", "main", "naoki/exec/t-1/1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Behind != 3 || got.Code != CodeBranchBehind {
		t.Fatalf("got %+v", got)
	}
}

func TestDetectRemote_ComparerUpToDate(t *testing.T) {
	t.Parallel()
	tips := tipComparer{tipMap: tipMap{}, ahead: 2, behind: 0}
	got, err := DetectRemote(context.Background(), tips, "acme", "repo", "main", "naoki/exec/t-1/1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.UpToDate || got.Code != CodeOK {
		t.Fatalf("got %+v", got)
	}
}

func TestDetectWorkspace_Behind(t *testing.T) {
	t.Parallel()
	_, ws, _ := setupBehindRepos(t)
	env := &localGitEnv{workspace: ws}
	got, err := DetectWorkspace(context.Background(), env, ws, "main")
	if err != nil {
		t.Fatal(err)
	}
	if got.UpToDate || got.Code != CodeBranchBehind || got.Behind < 1 {
		t.Fatalf("want behind, got %+v", got)
	}
}

func TestDetectWorkspace_UpToDate(t *testing.T) {
	t.Parallel()
	bare, ws, branch := setupBehindRepos(t)
	// Merge main into workspace so it is no longer behind.
	runGit(t, ws, "fetch", "origin", "main")
	runGit(t, ws, "merge", "--no-edit", "origin/main")
	_ = bare
	_ = branch
	env := &localGitEnv{workspace: ws}
	got, err := DetectWorkspace(context.Background(), env, ws, "main")
	if err != nil {
		t.Fatal(err)
	}
	if !got.UpToDate || got.Code != CodeOK {
		t.Fatalf("want up to date, got %+v", got)
	}
}

func TestUpdate_PushArgsNeverForce(t *testing.T) {
	t.Parallel()
	bare, ws, branch := setupBehindRepos(t)
	_ = bare
	env := &recordingGitEnv{localGitEnv: localGitEnv{workspace: ws}}
	_, err := Update(context.Background(), env, UpdateOptions{
		WorkspaceDir: ws,
		BaseBranch:   "main",
		PushBranch:   branch,
		AllowInPlace: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var sawUnshallow, sawDeepenMax bool
	for _, cmd := range env.cmds {
		if len(cmd) >= 2 && cmd[0] == "git" {
			for _, a := range cmd {
				if a == "--force" || a == "--force-with-lease" {
					t.Fatalf("force push forbidden on W3809 path: %v", cmd)
				}
				if a == "--unshallow" {
					sawUnshallow = true
				}
				if a == "--deepen" {
					for _, b := range cmd {
						if b == "2147483647" {
							sawDeepenMax = true
						}
					}
				}
			}
		}
	}
	if sawUnshallow {
		t.Fatal("non-shallow workspace should not unshallow")
	}
	if sawDeepenMax {
		t.Fatal("must not deepen to int32 max")
	}
}

type recordingGitEnv struct {
	localGitEnv
	cmds [][]string
}

func (e *recordingGitEnv) Exec(ctx context.Context, cmd []string, workdir string) (pod.ExecResult, error) {
	cp := append([]string(nil), cmd...)
	e.cmds = append(e.cmds, cp)
	return e.localGitEnv.Exec(ctx, cmd, workdir)
}

func TestUpdate_BehindWithoutInPlaceReturnsCTA(t *testing.T) {
	t.Parallel()
	bare, ws, branch := setupBehindRepos(t)
	_ = bare
	env := &localGitEnv{workspace: ws}
	_, err := Update(context.Background(), env, UpdateOptions{
		WorkspaceDir: ws,
		BaseBranch:   "main",
		PushBranch:   branch,
		AllowInPlace: false,
	})
	ge := AsError(err)
	if ge == nil || ge.Code != CodeBranchBehind || ge.CTA == "" {
		t.Fatalf("want branch_behind+CTA, got %v", err)
	}
}

func TestUpdate_CleanMergePushesWithoutForce(t *testing.T) {
	t.Parallel()
	bare, ws, branch := setupBehindRepos(t)
	env := &localGitEnv{workspace: ws}
	res, err := Update(context.Background(), env, UpdateOptions{
		WorkspaceDir: ws,
		BaseBranch:   "main",
		PushBranch:   branch,
		AllowInPlace: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != CodeBranchUpdated || !res.Pushed {
		t.Fatalf("got %+v", res)
	}
	mainTip := runGit(t, bare, "rev-parse", "main")
	headTip := runGit(t, bare, "rev-parse", branch)
	ancestor := exec.Command("git", "-C", bare, "merge-base", "--is-ancestor", mainTip, headTip)
	if out, err := ancestor.CombinedOutput(); err != nil {
		t.Fatalf("main not ancestor of head: %v\n%s", err, out)
	}
}

func TestUpdate_ConflictAborts(t *testing.T) {
	t.Parallel()
	bare, ws, branch := setupConflictRepos(t)
	_ = bare
	env := &localGitEnv{workspace: ws}
	res, err := Update(context.Background(), env, UpdateOptions{
		WorkspaceDir: ws,
		BaseBranch:   "main",
		PushBranch:   branch,
		AllowInPlace: true,
	})
	ge := AsError(err)
	if ge == nil || ge.Code != CodeMergeConflict {
		t.Fatalf("want merge_conflict, got res=%+v err=%v", res, err)
	}
	if len(res.ConflictPaths) == 0 && len(ge.Paths) == 0 {
		t.Fatal("expected conflict paths")
	}
	// Working tree must not remain mid-merge.
	status := runGit(t, ws, "status", "--porcelain")
	if strings.Contains(status, "UU ") || fileExists(filepath.Join(ws, ".git", "MERGE_HEAD")) {
		t.Fatalf("repo left half-merged: status=%q", status)
	}
}

func TestUpdate_LeaveConflictMarkers(t *testing.T) {
	t.Parallel()
	_, ws, branch := setupConflictRepos(t)
	env := &localGitEnv{workspace: ws}
	res, err := Update(context.Background(), env, UpdateOptions{
		WorkspaceDir:         ws,
		BaseBranch:           "main",
		PushBranch:           branch,
		AllowInPlace:         true,
		LeaveConflictMarkers: true,
	})
	ge := AsError(err)
	if ge == nil || ge.Code != CodeMergeConflict {
		t.Fatalf("want merge_conflict, got res=%+v err=%v", res, err)
	}
	if !MergeInProgress(context.Background(), env, ws) {
		t.Fatal("expected MERGE_HEAD with LeaveConflictMarkers")
	}
	if len(RemainingConflicts(context.Background(), env, ws)) == 0 {
		t.Fatal("expected remaining conflict paths")
	}
	AbortMerge(context.Background(), env, ws)
	if MergeInProgress(context.Background(), env, ws) {
		t.Fatal("AbortMerge should clear MERGE_HEAD")
	}
}

func TestEscalatePaths(t *testing.T) {
	t.Parallel()
	got := EscalatePaths([]string{"src/a.go", "package-lock.json", "logo.png", "package.json"})
	if len(got) != 2 || got[0] != "package-lock.json" || got[1] != "logo.png" {
		t.Fatalf("got %v", got)
	}
	if ShouldEscalate("package.json") {
		t.Fatal("package.json must be resolvable (not escalate)")
	}
}

func TestUpdate_RefusesProtectedPush(t *testing.T) {
	t.Parallel()
	bare, ws, _ := setupBehindRepos(t)
	_ = bare
	env := &localGitEnv{workspace: ws}
	_, err := Update(context.Background(), env, UpdateOptions{
		WorkspaceDir: ws,
		BaseBranch:   "main",
		PushBranch:   "main",
		AllowInPlace: true,
	})
	if err == nil || !strings.Contains(err.Error(), "protected") {
		t.Fatalf("want protected refusal, got %v", err)
	}
}

func setupBehindRepos(t *testing.T) (bare, ws, branch string) {
	t.Helper()
	bare = filepath.Join(t.TempDir(), "remote.git")
	ws = filepath.Join(t.TempDir(), "workspace")
	branch = "naoki/exec/t-1/1"
	runGit(t, "", "init", "--bare", bare)

	seed := filepath.Join(t.TempDir(), "seed")
	runGit(t, "", "clone", bare, seed)
	runGit(t, seed, "config", "user.email", "test@example.com")
	runGit(t, seed, "config", "user.name", "test")
	write(t, filepath.Join(seed, "base.txt"), "v1")
	runGit(t, seed, "add", "base.txt")
	runGit(t, seed, "commit", "-m", "base")
	runGit(t, seed, "branch", "-M", "main")
	runGit(t, seed, "checkout", "-b", branch)
	write(t, filepath.Join(seed, "feature.txt"), "feat")
	runGit(t, seed, "add", "feature.txt")
	runGit(t, seed, "commit", "-m", "feature")
	runGit(t, seed, "push", "origin", "main", branch)

	// Advance main so exec is behind.
	runGit(t, seed, "checkout", "main")
	write(t, filepath.Join(seed, "base.txt"), "v2")
	runGit(t, seed, "add", "base.txt")
	runGit(t, seed, "commit", "-m", "main advance")
	runGit(t, seed, "push", "origin", "main")

	runGit(t, "", "clone", "--branch", branch, bare, ws)
	runGit(t, ws, "config", "user.email", "test@example.com")
	runGit(t, ws, "config", "user.name", "test")
	return bare, ws, branch
}

func setupConflictRepos(t *testing.T) (bare, ws, branch string) {
	t.Helper()
	bare = filepath.Join(t.TempDir(), "remote.git")
	ws = filepath.Join(t.TempDir(), "workspace")
	branch = "naoki/exec/t-1/1"
	runGit(t, "", "init", "--bare", bare)

	seed := filepath.Join(t.TempDir(), "seed")
	runGit(t, "", "clone", bare, seed)
	runGit(t, seed, "config", "user.email", "test@example.com")
	runGit(t, seed, "config", "user.name", "test")
	write(t, filepath.Join(seed, "conflict.txt"), "base")
	runGit(t, seed, "add", "conflict.txt")
	runGit(t, seed, "commit", "-m", "base")
	runGit(t, seed, "branch", "-M", "main")
	runGit(t, seed, "checkout", "-b", branch)
	write(t, filepath.Join(seed, "conflict.txt"), "feature")
	runGit(t, seed, "add", "conflict.txt")
	runGit(t, seed, "commit", "-m", "feature")
	runGit(t, seed, "push", "origin", "main", branch)

	runGit(t, seed, "checkout", "main")
	write(t, filepath.Join(seed, "conflict.txt"), "main")
	runGit(t, seed, "add", "conflict.txt")
	runGit(t, seed, "commit", "-m", "main change")
	runGit(t, seed, "push", "origin", "main")

	runGit(t, "", "clone", "--branch", branch, bare, ws)
	runGit(t, ws, "config", "user.email", "test@example.com")
	runGit(t, ws, "config", "user.name", "test")
	return bare, ws, branch
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd = exec.Command("git", append([]string{"-C", dir}, args...)...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

type localGitEnv struct {
	workspace string
}

func (e *localGitEnv) Key() string        { return "local" }
func (e *localGitEnv) Ref() string        { return "local" }
func (e *localGitEnv) Spec() pod.Spec     { return pod.Spec{} }
func (e *localGitEnv) Status() pod.Status { return pod.StatusActive }
func (e *localGitEnv) Disconnect() error  { return nil }

func (e *localGitEnv) Exec(_ context.Context, cmd []string, _ string) (pod.ExecResult, error) {
	if len(cmd) >= 3 && cmd[0] == "sh" && cmd[1] == "-c" {
		out, err := exec.Command(cmd[0], cmd[1], cmd[2]).CombinedOutput()
		res := pod.ExecResult{Stdout: string(out), Stderr: string(out)}
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				res.ExitCode = exitErr.ExitCode()
				return res, nil
			}
			return res, err
		}
		return res, nil
	}
	if len(cmd) < 2 || cmd[0] != "git" {
		return pod.ExecResult{}, fmt.Errorf("unexpected command: %v", cmd)
	}
	args := append([]string(nil), cmd[1:]...)
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-C" {
			args[i+1] = e.workspace
		}
	}
	out, err := exec.Command("git", args...).CombinedOutput()
	res := pod.ExecResult{Stdout: string(out), Stderr: string(out)}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
			return res, nil
		}
		return res, err
	}
	return res, nil
}
