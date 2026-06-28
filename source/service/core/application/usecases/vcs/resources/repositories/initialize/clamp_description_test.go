package initialize

import (
	"strings"
	"testing"
)

func TestClampDescription(t *testing.T) {
	if got := clampDescription("  short  "); got != "short" {
		t.Errorf("short = %q, want %q", got, "short")
	}

	got := clampDescription(strings.Repeat("x", 500))
	if n := len([]rune(got)); n > maxRepoDescriptionLen {
		t.Errorf("clamped length = %d, want <= %d", n, maxRepoDescriptionLen)
	}
	if !strings.HasSuffix(got, "…") {
		t.Error("expected ellipsis suffix on truncation")
	}
}
