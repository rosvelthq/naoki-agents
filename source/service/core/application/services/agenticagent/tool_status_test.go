package agenticagent

import "testing"

func TestToolCallStatus_CompactShellOutput(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{name: "success", content: "exit: 0 · 3.4s\nok: true\nstdout:\nhi\nstderr:\n", want: "ok"},
		{name: "failure", content: "exit: 2 · 12.1s\nok: false\nstdout:\nstderr:\nboom", want: "error"},
		{name: "timeout", content: "exit: timeout after 120s (killed)\nok: false\nstdout:\nstderr:\n", want: "error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := toolCallStatus(tc.content, nil); got != tc.want {
				t.Fatalf("toolCallStatus() = %q, want %q", got, tc.want)
			}
		})
	}
}
