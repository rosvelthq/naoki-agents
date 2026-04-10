package tool_test

import (
	"errors"
	"strings"
	"testing"

	"naokiagents/core/domain/tool"
)

func TestFormatError_Envelope(t *testing.T) {
	err := errors.New("file not found")
	got := tool.FormatError("read_file", err)
	want := "[tool-error] read_file: file not found"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatError_LongError(t *testing.T) {
	msg := strings.Repeat("x", 20_000)
	err := errors.New(msg)
	got := tool.FormatError("shell_exec", err)

	if !strings.HasPrefix(got, "[tool-error] shell_exec: ") {
		t.Error("expected tool-error prefix")
	}
	if !strings.Contains(got, "[truncated") {
		t.Error("expected truncation in long error")
	}
}
