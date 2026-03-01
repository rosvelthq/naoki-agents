package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitCommit_StageAll(t *testing.T) {
	dir := initTestRepo(t)
	os.WriteFile(filepath.Join(dir, "new.txt"), []byte("content"), 0644)

	res := gitCommit(map[string]interface{}{
		"path":    dir,
		"message": "add new file",
	})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "add new file") {
		t.Errorf("expected commit message in output: %q", res.Output)
	}

	statusRes := gitStatus(map[string]interface{}{"path": dir})
	if strings.Contains(statusRes.Output, "new.txt") {
		t.Errorf("new.txt should be committed, not in status: %q", statusRes.Output)
	}
}

func TestGitCommit_SelectivePaths(t *testing.T) {
	dir := initTestRepo(t)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0644)

	res := gitCommit(map[string]interface{}{
		"path":       dir,
		"message":    "add a only",
		"file_paths": "a.txt",
	})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}

	statusRes := gitStatus(map[string]interface{}{"path": dir})
	if !strings.Contains(statusRes.Output, "b.txt") {
		t.Errorf("b.txt should still be untracked: %q", statusRes.Output)
	}
}

func TestGitCommit_EmptyMessage(t *testing.T) {
	dir := initTestRepo(t)
	res := gitCommit(map[string]interface{}{
		"path":    dir,
		"message": "",
	})
	if res.Success {
		t.Fatal("expected failure for empty message")
	}
}

func TestGitCommit_NothingToCommit(t *testing.T) {
	dir := initTestRepo(t)
	res := gitCommit(map[string]interface{}{
		"path":    dir,
		"message": "empty",
	})
	if res.Success {
		t.Fatal("expected failure when nothing to commit")
	}
}
