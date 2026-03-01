package git

import (
	"strings"
	"testing"
)

func TestGitBranch_List(t *testing.T) {
	dir := initTestRepo(t)
	run(dir, "branch", "dev")
	run(dir, "branch", "staging")

	res := gitBranch(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "dev") || !strings.Contains(res.Output, "staging") {
		t.Errorf("expected dev and staging in output: %q", res.Output)
	}
}

func TestGitBranch_Delete(t *testing.T) {
	dir := initTestRepo(t)
	run(dir, "branch", "to-delete")

	res := gitBranch(map[string]interface{}{
		"path":   dir,
		"delete": "to-delete",
	})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}

	listRes := gitBranch(map[string]interface{}{"path": dir})
	if strings.Contains(listRes.Output, "to-delete") {
		t.Errorf("branch should be deleted: %q", listRes.Output)
	}
}

func TestGitBranch_DeleteNonexistent(t *testing.T) {
	dir := initTestRepo(t)
	res := gitBranch(map[string]interface{}{
		"path":   dir,
		"delete": "nope",
	})
	if res.Success {
		t.Fatal("expected failure for nonexistent branch")
	}
}

func TestGitBranch_NotARepo(t *testing.T) {
	dir := t.TempDir()
	res := gitBranch(map[string]interface{}{"path": dir})
	if res.Success {
		t.Fatal("expected failure for non-repo directory")
	}
}
