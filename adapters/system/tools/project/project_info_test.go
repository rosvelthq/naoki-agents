package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectInfo_DetectsGoMod(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/foo\n\ngo 1.21\n"), 0644)

	res := projectInfo(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "go.mod") {
		t.Errorf("expected go.mod header: %q", res.Output)
	}
	if !strings.Contains(res.Output, "module example.com/foo") {
		t.Errorf("expected module content: %q", res.Output)
	}
}

func TestProjectInfo_MultipleConfigs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0644)
	os.WriteFile(filepath.Join(dir, "Makefile"), []byte("all:\n\techo ok\n"), 0644)

	res := projectInfo(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "go.mod") || !strings.Contains(res.Output, "Makefile") {
		t.Errorf("expected both configs: %q", res.Output)
	}
}

func TestProjectInfo_NoConfigs(t *testing.T) {
	dir := t.TempDir()
	res := projectInfo(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "no recognized config") {
		t.Errorf("expected no-config message: %q", res.Output)
	}
}

func TestProjectInfo_TruncatesLargeFiles(t *testing.T) {
	dir := t.TempDir()
	large := strings.Repeat("x", maxConfigBytes+1000)
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(large), 0644)

	res := projectInfo(map[string]interface{}{"path": dir})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "truncated") {
		t.Errorf("expected truncation notice: %q", res.Output)
	}
}
