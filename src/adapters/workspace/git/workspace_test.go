package git

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type call struct {
	Dir  string
	Name string
	Args []string
}

type mockRunner struct {
	calls   []call
	results map[string]string // key: "name args..." -> stdout
	errors  map[string]error
}

func newMockRunner() *mockRunner {
	return &mockRunner{
		results: make(map[string]string),
		errors:  make(map[string]error),
	}
}

func (m *mockRunner) Run(_ context.Context, dir string, name string, args ...string) (string, error) {
	m.calls = append(m.calls, call{Dir: dir, Name: name, Args: args})
	key := name + " " + strings.Join(args, " ")
	if err, ok := m.errors[key]; ok {
		return "", err
	}
	if result, ok := m.results[key]; ok {
		return result, nil
	}
	return "", nil
}

func TestCreateWorktree(t *testing.T) {
	runner := newMockRunner()
	// Branch does not exist on remote.
	runner.errors["git rev-parse --verify refs/remotes/origin/naoki/issue-1"] = fmt.Errorf("fatal: not a valid object name")
	mgr := New("/repo", ".worktrees", runner)

	path, err := mgr.CreateWorktree(context.Background(), "ISSUE-1", "naoki/issue-1", "main")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	if path != "/repo/.worktrees/ISSUE-1" {
		t.Errorf("path = %q, want /repo/.worktrees/ISSUE-1", path)
	}

	// Expected: fetch baseBranch, fetch branchName, worktree remove, branch -D, rev-parse, worktree add
	if len(runner.calls) != 6 {
		t.Fatalf("expected 6 calls, got %d: %v", len(runner.calls), runner.calls)
	}

	fetch := runner.calls[0]
	if strings.Join(fetch.Args, " ") != "fetch origin main" {
		t.Errorf("fetch args = %v", fetch.Args)
	}

	fetchBranch := runner.calls[1]
	if strings.Join(fetchBranch.Args, " ") != "fetch origin naoki/issue-1" {
		t.Errorf("fetch branch args = %v", fetchBranch.Args)
	}

	branchDel := runner.calls[3]
	if strings.Join(branchDel.Args, " ") != "branch -D naoki/issue-1" {
		t.Errorf("branch delete args = %v", branchDel.Args)
	}

	add := runner.calls[5]
	expected := "worktree add -b naoki/issue-1 /repo/.worktrees/ISSUE-1 origin/main"
	if strings.Join(add.Args, " ") != expected {
		t.Errorf("worktree add args = %q, want %q", strings.Join(add.Args, " "), expected)
	}
}

func TestCreateWorktreeResumesFromRemote(t *testing.T) {
	runner := newMockRunner()
	// Branch exists on remote — rev-parse succeeds.
	runner.results["git rev-parse --verify refs/remotes/origin/naoki/issue-1"] = "abc123"
	mgr := New("/repo", ".worktrees", runner)

	path, err := mgr.CreateWorktree(context.Background(), "ISSUE-1", "naoki/issue-1", "main")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	if path != "/repo/.worktrees/ISSUE-1" {
		t.Errorf("path = %q", path)
	}

	// Final worktree add should use origin/branchName, not origin/baseBranch.
	add := runner.calls[len(runner.calls)-1]
	expected := "worktree add -b naoki/issue-1 /repo/.worktrees/ISSUE-1 origin/naoki/issue-1"
	if strings.Join(add.Args, " ") != expected {
		t.Errorf("worktree add args = %q, want %q", strings.Join(add.Args, " "), expected)
	}
}

func TestCreateWorktreeFetchBranchNotFound(t *testing.T) {
	runner := newMockRunner()
	// Second fetch (branchName) fails — branch not on remote.
	runner.errors["git fetch origin naoki/issue-1"] = fmt.Errorf("fatal: couldn't find remote ref naoki/issue-1")
	// rev-parse also fails (no tracking ref).
	runner.errors["git rev-parse --verify refs/remotes/origin/naoki/issue-1"] = fmt.Errorf("fatal: not a valid object name")
	mgr := New("/repo", ".worktrees", runner)

	path, err := mgr.CreateWorktree(context.Background(), "ISSUE-1", "naoki/issue-1", "main")
	if err != nil {
		t.Fatalf("should succeed despite branch fetch failure: %v", err)
	}

	if path != "/repo/.worktrees/ISSUE-1" {
		t.Errorf("path = %q", path)
	}

	// Should use baseBranch since remote branch doesn't exist.
	add := runner.calls[len(runner.calls)-1]
	expected := "worktree add -b naoki/issue-1 /repo/.worktrees/ISSUE-1 origin/main"
	if strings.Join(add.Args, " ") != expected {
		t.Errorf("worktree add args = %q, want %q", strings.Join(add.Args, " "), expected)
	}
}

func TestCreateWorktreeAbsoluteDir(t *testing.T) {
	runner := newMockRunner()
	runner.errors["git rev-parse --verify refs/remotes/origin/naoki/issue-1"] = fmt.Errorf("not found")
	mgr := New("/repo", "/tmp/worktrees", runner)

	path, err := mgr.CreateWorktree(context.Background(), "ISSUE-1", "naoki/issue-1", "main")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	if path != "/tmp/worktrees/ISSUE-1" {
		t.Errorf("path = %q, want /tmp/worktrees/ISSUE-1", path)
	}
}

func TestCreateWorktreeFetchFailure(t *testing.T) {
	runner := newMockRunner()
	runner.errors["git fetch origin main"] = fmt.Errorf("fatal: could not read from remote")
	mgr := New("/repo", ".worktrees", runner)

	_, err := mgr.CreateWorktree(context.Background(), "ISSUE-1", "naoki/issue-1", "main")
	if err == nil {
		t.Fatal("expected error when fetch fails")
	}
	if !strings.Contains(err.Error(), "fetch origin main") {
		t.Errorf("error should mention fetch, got: %v", err)
	}
}

func TestCleanupWorktree(t *testing.T) {
	runner := newMockRunner()
	mgr := New("/repo", ".worktrees", runner)

	if err := mgr.CleanupWorktree(context.Background(), "ISSUE-1"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	c := runner.calls[0]
	expected := []string{"worktree", "remove", "/repo/.worktrees/ISSUE-1", "--force"}
	if strings.Join(c.Args, " ") != strings.Join(expected, " ") {
		t.Errorf("args = %v, want %v", c.Args, expected)
	}
}

func TestCommitChanges(t *testing.T) {
	runner := newMockRunner()
	mgr := New("/repo", ".worktrees", runner)

	if err := mgr.CommitChanges(context.Background(), "/repo/.worktrees/ISSUE-1", "fix: something"); err != nil {
		t.Fatalf("commit: %v", err)
	}

	if len(runner.calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(runner.calls))
	}

	add := runner.calls[0]
	if add.Dir != "/repo/.worktrees/ISSUE-1" {
		t.Errorf("add dir = %q", add.Dir)
	}
	if strings.Join(add.Args, " ") != "add -A" {
		t.Errorf("add args = %v", add.Args)
	}

	commit := runner.calls[1]
	if strings.Join(commit.Args, " ") != "commit -m fix: something" {
		t.Errorf("commit args = %v", commit.Args)
	}
}

func TestCommitChangesEmptyCommit(t *testing.T) {
	runner := newMockRunner()
	runner.errors["git commit -m no changes"] = fmt.Errorf("nothing to commit")
	mgr := New("/repo", ".worktrees", runner)

	err := mgr.CommitChanges(context.Background(), "/repo/.worktrees/ISSUE-1", "no changes")
	if err != nil {
		t.Errorf("empty commit should not error, got: %v", err)
	}
}

func TestGeneratePRBody(t *testing.T) {
	body := GeneratePRBody("ISSUE-42", "Fix the login bug", "Resolved race condition in auth handler", "", []string{"auth/handler.go", "auth/handler_test.go"})

	if !strings.Contains(body, "ISSUE-42") {
		t.Error("body should contain issue ID")
	}
	if !strings.Contains(body, "Fix the login bug") {
		t.Error("body should contain issue title")
	}
	if !strings.Contains(body, "Resolved race condition") {
		t.Error("body should contain summary")
	}
	if !strings.Contains(body, "`auth/handler.go`") {
		t.Error("body should contain file paths")
	}
}

func TestGeneratePRBodyWithURL(t *testing.T) {
	body := GeneratePRBody("ISSUE-42", "Fix bug", "", "https://notion.so/page-123", nil)

	if !strings.Contains(body, "[ISSUE-42](https://notion.so/page-123)") {
		t.Errorf("body should contain hyperlinked issue ID, got: %s", body)
	}
}

func TestGeneratePRBodyEmpty(t *testing.T) {
	body := GeneratePRBody("ISSUE-1", "Title", "", "", nil)
	if strings.Contains(body, "Files Modified") {
		t.Error("body should not have files section when empty")
	}
	if strings.Contains(body, "Summary") {
		t.Error("body should not have summary section when empty")
	}
}

func TestCreatePRNewBranch(t *testing.T) {
	runner := newMockRunner()
	// No existing PR
	runner.errors["gh pr view --json url -q .url"] = fmt.Errorf("no pull requests found")
	runner.results["gh pr create --title Fix bug --body Fixes the bug --base main"] = "https://github.com/org/repo/pull/42\n"
	mgr := New("/repo", ".worktrees", runner)

	url, err := mgr.CreatePR(context.Background(), "/repo/.worktrees/ISSUE-1", "Fix bug", "Fixes the bug", "main")
	if err != nil {
		t.Fatalf("create pr: %v", err)
	}

	if url != "https://github.com/org/repo/pull/42" {
		t.Errorf("url = %q", url)
	}

	// push, pr view (not found), pr create
	if len(runner.calls) != 3 {
		t.Fatalf("expected 3 calls, got %d", len(runner.calls))
	}

	push := runner.calls[0]
	if strings.Join(push.Args, " ") != "push -u origin HEAD" {
		t.Errorf("push args = %v", push.Args)
	}
}

func TestCreatePRPushFailure(t *testing.T) {
	runner := newMockRunner()
	runner.errors["git push -u origin HEAD"] = fmt.Errorf("rejected: failed to push some refs")
	mgr := New("/repo", ".worktrees", runner)

	_, err := mgr.CreatePR(context.Background(), "/repo/.worktrees/ISSUE-1", "Fix", "Body", "main")
	if err == nil {
		t.Fatal("expected error when push fails")
	}
	if !strings.Contains(err.Error(), "git push") {
		t.Errorf("error should mention git push, got: %v", err)
	}

	// Only one call — push failed, no force-push retry.
	if len(runner.calls) != 1 {
		t.Errorf("expected 1 call (no force-push retry), got %d", len(runner.calls))
	}
}

func TestCreatePRAlreadyExists(t *testing.T) {
	runner := newMockRunner()
	// PR already exists
	runner.results["gh pr view --json url -q .url"] = "https://github.com/org/repo/pull/99\n"
	mgr := New("/repo", ".worktrees", runner)

	url, err := mgr.CreatePR(context.Background(), "/repo/.worktrees/ISSUE-1", "Fix bug", "Updated body", "main")
	if err != nil {
		t.Fatalf("should succeed with existing PR, got: %v", err)
	}

	if url != "https://github.com/org/repo/pull/99" {
		t.Errorf("url = %q, want existing PR URL", url)
	}

	// push, pr view (found), pr edit
	if len(runner.calls) != 3 {
		t.Fatalf("expected 3 calls, got %d", len(runner.calls))
	}

	edit := runner.calls[2]
	if edit.Name != "gh" || strings.Join(edit.Args, " ") != "pr edit --title Fix bug --body Updated body" {
		t.Errorf("expected gh pr edit, got: %s %v", edit.Name, edit.Args)
	}
}
