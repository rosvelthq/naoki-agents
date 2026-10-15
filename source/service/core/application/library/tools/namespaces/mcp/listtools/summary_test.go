package listtools

import (
	"strings"
	"testing"
)

func TestToolSummary_FirstSentenceAndLimit(t *testing.T) {
	if got := toolSummary("First sentence. Second sentence."); got != "First sentence." {
		t.Fatalf("toolSummary() = %q", got)
	}
	if got := toolSummary(strings.Repeat("x", 200)); len(got) > 120 {
		t.Fatalf("summary has %d bytes, want at most 120", len(got))
	}
}
