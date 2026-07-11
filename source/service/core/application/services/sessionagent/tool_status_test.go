package sessionagent

import "testing"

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
