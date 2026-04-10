package tool_test

import (
	"strings"
	"testing"

	"naokiagents/core/domain/tool"
)

func TestTruncateOutput_NoOp(t *testing.T) {
	s := "hello world"
	got := tool.TruncateOutput(s, 100)
	if got != s {
		t.Errorf("expected unchanged string, got %q", got)
	}
}

func TestTruncateOutput_ExactLimit(t *testing.T) {
	s := "12345"
	got := tool.TruncateOutput(s, 5)
	if got != s {
		t.Errorf("expected unchanged string at exact limit, got %q", got)
	}
}

func TestTruncateOutput_Symmetric(t *testing.T) {
	s := strings.Repeat("x", 1000)
	got := tool.TruncateOutput(s, 100)

	if !strings.Contains(got, "[truncated") {
		t.Error("expected truncation marker")
	}
	// Head should be first 50 chars
	if !strings.HasPrefix(got, strings.Repeat("x", 50)) {
		t.Error("expected head preserved")
	}
	// Tail should be last 50 chars
	if !strings.HasSuffix(got, strings.Repeat("x", 50)) {
		t.Error("expected tail preserved")
	}
}

func TestTruncateLines_NoOp(t *testing.T) {
	s := "line1\nline2\nline3"
	got := tool.TruncateLines(s, 10)
	if got != s {
		t.Errorf("expected unchanged, got %q", got)
	}
}

func TestTruncateLines_Symmetric(t *testing.T) {
	var lines []string
	for i := 0; i < 100; i++ {
		lines = append(lines, "line")
	}
	s := strings.Join(lines, "\n")

	got := tool.TruncateLines(s, 10)
	if !strings.Contains(got, "[truncated 90 lines]") {
		t.Errorf("expected truncation marker, got: %s", got)
	}
	// Should have 5 head + marker + 5 tail
	resultLines := strings.Split(got, "\n")
	if len(resultLines) != 11 { // 5 head + 1 marker + 5 tail
		t.Errorf("expected 11 lines, got %d", len(resultLines))
	}
}

func TestTruncateError_Caps(t *testing.T) {
	s := strings.Repeat("e", 20_000)
	got := tool.TruncateError(s)
	if !strings.Contains(got, "[truncated") {
		t.Error("expected truncation for long error")
	}
}

func TestTruncateError_Short(t *testing.T) {
	s := "short error"
	got := tool.TruncateError(s)
	if got != s {
		t.Errorf("short error should be unchanged, got %q", got)
	}
}

func TestClampLineWidth(t *testing.T) {
	s := strings.Repeat("a", 3000) + "\nshort"
	got := tool.ClampLineWidth(s, 2000)
	lines := strings.Split(got, "\n")
	if len(lines[0]) != 2003 { // 2000 + "..."
		t.Errorf("expected clamped line, got len %d", len(lines[0]))
	}
	if lines[1] != "short" {
		t.Errorf("short line should be unchanged, got %q", lines[1])
	}
}
