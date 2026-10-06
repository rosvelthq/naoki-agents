package run

import (
	"errors"
	"testing"

	"naokiagents/service/core/application/unit"
)

// A command failing inside sh must not look like sh itself being absent: that
// fell through to bash and cmd and replaced the real error (gradle, curl).
func TestShellBinaryMissing_OnlyWhenTheShellItselfIsAbsent(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		res   unit.Result
		shell string
		want  bool
	}{
		{"command not found inside sh", unit.Result{ExitCode: 127, Stderr: "sh: curl: not found\n"}, "sh", false},
		{"gradle failure mentioning sh", unit.Result{ExitCode: 1, Stderr: "ERROR: JAVA_HOME is not set and no 'java' command could be found in your PATH.\nshould"}, "sh", false},
		{"bash absent (busybox)", unit.Result{ExitCode: 127, Stderr: "bash: not found\n"}, "bash", true},
		{"bash absent (runc)", unit.Result{ExitCode: 127, Stderr: `exec: "bash": executable file not found in $PATH`}, "bash", true},
		{"exit 0 never missing", unit.Result{ExitCode: 0, Stdout: "bash: not found"}, "bash", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shellBinaryMissing(tc.res, tc.shell); got != tc.want {
				t.Fatalf("shellBinaryMissing() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShellErrMissing(t *testing.T) {
	t.Parallel()
	if !shellErrMissing(errors.New(`nkpod exec HTTP 500: exec: "bash": executable file not found in $PATH`), "bash") {
		t.Fatal("bash missing from transport error not detected")
	}
	if shellErrMissing(errors.New("Exec: UNAVAILABLE: context deadline exceeded"), "sh") {
		t.Fatal("a timeout is not a missing shell")
	}
}

func TestShellCandidates_NoWindowsShellOnUnix(t *testing.T) {
	t.Parallel()
	for _, c := range shellCandidates() {
		if c.name == "cmd" {
			t.Fatal("cmd must not be tried on a Linux guest")
		}
	}
}
