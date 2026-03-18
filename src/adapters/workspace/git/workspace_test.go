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
	mgr := New("/repo", ".worktrees", runner)

	path, err := mgr.CreateWorktree(context.Background(), "ISSUE-1", "naoki/issue-1")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	if path != "/repo/.worktrees/ISSUE-1" {
		t.Errorf("path = %q, want /repo/.worktrees/ISSUE-1", path)
	}

	// Should have: remove (cleanup stale), prune, add -b
	if len(runner.calls) != 3 {
		t.Fatalf("expected 3 calls, got %d", len(runner.calls))
	}
	c := runner.calls[2] // the worktree add call
	if c.Dir != "/repo" {
		t.Errorf("dir = %q, want /repo", c.Dir)
	}
	if c.Name != "git" {
		t.Errorf("name = %q, want git", c.Name)
	}
	expected := []string{"worktree", "add", "-b", "naoki/issue-1", "/repo/.worktrees/ISSUE-1"}
	if strings.Join(c.Args, " ") != strings.Join(expected, " ") {
		t.Errorf("args = %v, want %v", c.Args, expected)
	}
}

func TestCreateWorktreeAbsoluteDir(t *testing.T) {
	runner := newMockRunner()
	mgr := New("/repo", "/tmp/worktrees", runner)

	path, err := mgr.CreateWorktree(context.Background(), "ISSUE-1", "naoki/issue-1")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	if path != "/tmp/worktrees/ISSUE-1" {
		t.Errorf("path = %q, want /tmp/worktrees/ISSUE-1", path)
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

	// git add -A
	add := runner.calls[0]
	if add.Dir != "/repo/.worktrees/ISSUE-1" {
		t.Errorf("add dir = %q", add.Dir)
	}
	if strings.Join(add.Args, " ") != "add -A" {
		t.Errorf("add args = %v", add.Args)
	}

	// git commit -m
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
	body := GeneratePRBody("ISSUE-42", "Fix the login bug", "Resolved race condition in auth handler", []string{"auth/handler.go", "auth/handler_test.go"})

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

func TestGeneratePRBodyEmpty(t *testing.T) {
	body := GeneratePRBody("ISSUE-1", "Title", "", nil)
	if strings.Contains(body, "Files Modified") {
		t.Error("body should not have files section when empty")
	}
	if strings.Contains(body, "Summary") {
		t.Error("body should not have summary section when empty")
	}
}

func TestCreatePR(t *testing.T) {
	runner := newMockRunner()
	runner.results["gh pr create --title Fix bug --body Fixes the bug"] = "https://github.com/org/repo/pull/42"
	mgr := New("/repo", ".worktrees", runner)

	url, err := mgr.CreatePR(context.Background(), "/repo/.worktrees/ISSUE-1", "Fix bug", "Fixes the bug")
	if err != nil {
		t.Fatalf("create pr: %v", err)
	}

	if url != "https://github.com/org/repo/pull/42" {
		t.Errorf("url = %q", url)
	}

	// Should have push + pr create = 2 calls
	if len(runner.calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(runner.calls))
	}

	push := runner.calls[0]
	if strings.Join(push.Args, " ") != "push -u origin HEAD" {
		t.Errorf("push args = %v", push.Args)
	}
}
