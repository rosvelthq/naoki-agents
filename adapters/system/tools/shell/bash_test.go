package shell

import (
	"strings"
	"testing"
)

func TestBash_Success(t *testing.T) {
	res := bash(map[string]interface{}{"command": "echo hello"})
	if !res.Success {
		t.Fatalf("bash failed: %s", res.Output)
	}
	if !strings.Contains(res.Output, "hello") {
		t.Errorf("expected hello in output: %q", res.Output)
	}
}

func TestBash_WorkingDir(t *testing.T) {
	dir := t.TempDir()
	res := bash(map[string]interface{}{
		"command":     "pwd",
		"working_dir": dir,
	})
	if !res.Success {
		t.Fatalf("bash failed: %s", res.Output)
	}
	if res.Output != dir && !strings.HasPrefix(res.Output, dir) {
		t.Errorf("expected cwd under %q, got %q", dir, res.Output)
	}
}

func TestBash_ExitNonZero(t *testing.T) {
	res := bash(map[string]interface{}{"command": "exit 42"})
	if res.Success {
		t.Fatal("expected failure for exit 42")
	}
	if res.Output == "" {
		t.Error("expected error message")
	}
}

func TestBash_EmptyCommand(t *testing.T) {
	res := bash(map[string]interface{}{"command": ""})
	if res.Success {
		t.Fatal("expected failure for empty command")
	}
}

func TestBash_Timeout(t *testing.T) {
	res := bash(map[string]interface{}{
		"command":    "sleep 2",
		"timeout_ms": 100,
	})
	if res.Success {
		t.Fatal("expected timeout failure")
	}
	if !strings.Contains(res.Output, "timed out") {
		t.Errorf("expected timeout message, got %q", res.Output)
	}
}
