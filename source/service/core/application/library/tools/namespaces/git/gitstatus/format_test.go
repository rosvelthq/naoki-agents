package gitstatus

import (
	"strings"
	"testing"
)

func TestFormatStatus_ConvertsPorcelainToTOON(t *testing.T) {
	got := formatStatus("## feat/tool-output...origin/feat/tool-output [ahead 1]\n M README.md\nA  new.go\n D old.go\nR  old.txt -> new.txt\n?? scratch.txt\n")
	for _, want := range []string{
		"changes[5,]{path,state}:",
		"README.md,modified",
		"new.go,added",
		"old.go,deleted",
		"new.txt,renamed",
		"scratch.txt,untracked",
		`branch: "feat/tool-output...origin/feat/tool-output [ahead 1]"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
}

func TestFormatStatus_Clean(t *testing.T) {
	if got := formatStatus("## main\n"); got != "clean" {
		t.Fatalf("formatStatus() = %q, want clean", got)
	}
}
