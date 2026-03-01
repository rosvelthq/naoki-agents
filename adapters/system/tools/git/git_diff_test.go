package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitDiff_NoDifferences(t *testing.T) {
	dir := initTestRepo(t)
	res := gitDiff(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if res.Output != "no differences" {
		t.Errorf("expected 'no differences', got %q", res.Output)
	}
}

func TestGitDiff_UnstagedChanges(t *testing.T) {
	dir := initTestRepo(t)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# modified\n"), 0644)

	res := gitDiff(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "modified") {
		t.Errorf("expected diff content: %q", res.Output)
	}
}

func TestGitDiff_Staged(t *testing.T) {
	dir := initTestRepo(t)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# staged change\n"), 0644)
	run(dir, "add", "README.md")

	res := gitDiff(map[string]interface{}{"path": dir, "staged": true})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "staged change") {
		t.Errorf("expected staged diff: %q", res.Output)
	}
}

func TestGitDiff_FilePath(t *testing.T) {
	dir := initTestRepo(t)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# changed\n"), 0644)
	os.WriteFile(filepath.Join(dir, "other.txt"), []byte("other\n"), 0644)
	run(dir, "add", "other.txt")

	res := gitDiff(map[string]interface{}{"path": dir, "file_path": "README.md"})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if strings.Contains(res.Output, "other.txt") {
		t.Errorf("should not contain other.txt: %q", res.Output)
	}
}
