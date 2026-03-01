package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitLog_OneCommit(t *testing.T) {
	dir := initTestRepo(t)
	res := gitLog(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "initial commit") {
		t.Errorf("expected 'initial commit' in log: %q", res.Output)
	}
}

func TestGitLog_CountLimit(t *testing.T) {
	dir := initTestRepo(t)
	for i := 0; i < 5; i++ {
		os.WriteFile(filepath.Join(dir, "f.txt"), []byte(string(rune('a'+i))), 0644)
		run(dir, "add", "-A")
		run(dir, "commit", "-m", "commit")
	}

	res := gitLog(map[string]interface{}{"path": dir, "count": 3})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	lines := strings.Split(strings.TrimSpace(res.Output), "\n")
	if len(lines) != 3 {
		t.Errorf("expected 3 lines, got %d: %q", len(lines), res.Output)
	}
}

func TestGitLog_FileFilter(t *testing.T) {
	dir := initTestRepo(t)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0644)
	run(dir, "add", "-A")
	run(dir, "commit", "-m", "add a")

	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0644)
	run(dir, "add", "-A")
	run(dir, "commit", "-m", "add b")

	res := gitLog(map[string]interface{}{"path": dir, "file_path": "a.txt"})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if strings.Contains(res.Output, "add b") {
		t.Errorf("should not include 'add b': %q", res.Output)
	}
	if !strings.Contains(res.Output, "add a") {
		t.Errorf("should include 'add a': %q", res.Output)
	}
}

func TestGitLog_NotARepo(t *testing.T) {
	dir := t.TempDir()
	res := gitLog(map[string]interface{}{"path": dir})
	if res.Success {
		t.Fatal("expected failure for non-repo directory")
	}
}
