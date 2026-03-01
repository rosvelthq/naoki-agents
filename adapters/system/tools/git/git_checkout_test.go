package git

import (
	"strings"
	"testing"
)

func TestGitCheckout_CreateBranch(t *testing.T) {
	dir := initTestRepo(t)
	res := gitCheckout(map[string]interface{}{
		"path":   dir,
		"branch": "feature-x",
		"create": true,
	})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}

	branchRes := gitBranch(map[string]interface{}{"path": dir})
	if !strings.Contains(branchRes.Output, "feature-x") {
		t.Errorf("expected feature-x in branches: %q", branchRes.Output)
	}
}

func TestGitCheckout_SwitchBranch(t *testing.T) {
	dir := initTestRepo(t)
	run(dir, "branch", "dev")

	res := gitCheckout(map[string]interface{}{
		"path":   dir,
		"branch": "dev",
	})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
}

func TestGitCheckout_NonexistentBranch(t *testing.T) {
	dir := initTestRepo(t)
	res := gitCheckout(map[string]interface{}{
		"path":   dir,
		"branch": "nope",
	})
	if res.Success {
		t.Fatal("expected failure for nonexistent branch")
	}
}

func TestGitCheckout_EmptyBranch(t *testing.T) {
	res := gitCheckout(map[string]interface{}{"branch": ""})
	if res.Success {
		t.Fatal("expected failure for empty branch name")
	}
}
