package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitStatus_Clean(t *testing.T) {
	dir := initTestRepo(t)
	res := gitStatus(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "master") && !strings.Contains(res.Output, "main") {
		t.Errorf("expected branch name in output: %q", res.Output)
	}
}

func TestGitStatus_UntrackedFile(t *testing.T) {
	dir := initTestRepo(t)
	os.WriteFile(filepath.Join(dir, "new.txt"), []byte("hello"), 0644)

	res := gitStatus(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "new.txt") {
		t.Errorf("expected new.txt in status: %q", res.Output)
	}
}

func TestGitStatus_NotARepo(t *testing.T) {
	dir := t.TempDir()
	res := gitStatus(map[string]interface{}{"path": dir})
	if res.Success {
		t.Fatal("expected failure for non-repo directory")
	}
}
