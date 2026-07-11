package run_test

import (
	"testing"

	shellrun "naokiagents/service/core/application/library/tools/namespaces/shell/run"
)

func TestCommandLooksFailed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		exit   int
		stdout string
		stderr string
		want   bool
	}{
		{name: "ok", exit: 0, stdout: "hi", want: false},
		{name: "nonzero", exit: 1, want: true},
		{name: "eaddrinuse exit0", exit: 0, stderr: "Error: listen EADDRINUSE: address already in use 0.0.0.0:3000", want: true},
		{name: "failed start", exit: 0, stderr: "Failed to start server", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shellrun.CommandLooksFailed(tc.exit, tc.stdout, tc.stderr)
			if got != tc.want {
				t.Fatalf("CommandLooksFailed() = %v, want %v", got, tc.want)
			}
		})
	}
}
