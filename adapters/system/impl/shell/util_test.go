package shell

import (
	"strings"
	"testing"
)

// extractPid parses "started pid=123" style output.
func extractPid(s string) int {
	const prefix = "pid="
	if i := strings.Index(s, prefix); i >= 0 {
		i += len(prefix)
		end := i
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		if end > i {
			var pid int
			for j := i; j < end; j++ {
				pid = pid*10 + int(s[j]-'0')
			}
			return pid
		}
	}
	return 0
}

func TestExtractPid(t *testing.T) {
	if got := extractPid("started pid=42 — use read_output"); got != 42 {
		t.Errorf("extractPid got %d", got)
	}
}
