package sessionagent

import (
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

func TestToolCallStatus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		content string
		err     error
		want    string
	}{
		{name: "plain ok", content: "updated", want: "ok"},
		{name: "shell ok", content: `{"ok":true,"exit":0,"stdout":"hi","stderr":""}`, want: "ok"},
		{name: "shell exit1", content: `{"ok":false,"exit":1,"stdout":"","stderr":"boom"}`, want: "error"},
		{name: "shell eaddrinuse", content: `{"ok":false,"exit":0,"stdout":"STARTED","stderr":"EADDRINUSE"}`, want: "error"},
		{name: "compact shell success", content: "exit: 0 · 3.4s\nok: true\nstdout:\nhi\nstderr:\n", want: "ok"},
		{name: "compact shell failure", content: "exit: 2 · 12.1s\nok: false\nstdout:\nstderr:\nboom", want: "error"},
		{name: "compact shell timeout", content: "exit: timeout after 120s (killed)\nok: false\nstdout:\nstderr:\n", want: "error"},
		{name: "enable fail", content: `{"ok":false,"code":"environment_error","last_error":"port 10001","do_not_retry":true}`, want: "error"},
		{name: "unknown workspace", content: `{"ok":false,"error":"list_dir: unknown workspace \"x\""}`, want: "error"},
		{name: "tool error prefix", content: "tool error: boom", want: "error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := toolCallStatus(tc.content, tc.err)
			if got != tc.want {
				t.Fatalf("toolCallStatus() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFinishedPreviewCarriesRealOutput(t *testing.T) {
	t.Parallel()
	if got := finishedPreview(agentloopsvc.ToolOutput{Content: `{"ok":true,"stdout":"hi"}`}); got != `{"ok":true,"stdout":"hi"}` {
		t.Fatalf("preview = %q", got)
	}
	if got := finishedPreview(agentloopsvc.ToolOutput{Content: "  "}); got != "ok" {
		t.Fatalf("empty content should fall back to human string, got %q", got)
	}
	if got := finishedPreview(agentloopsvc.ToolOutput{Abort: true}); got != "aborted" {
		t.Fatalf("got %q", got)
	}
}
