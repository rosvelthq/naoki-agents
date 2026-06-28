package github

import (
	"strings"
	"testing"
)

func TestClampRepoDescription(t *testing.T) {
	short := "A small repo"
	if got := clampRepoDescription(short); got != short {
		t.Errorf("short description changed: %q", got)
	}

	long := strings.Repeat("x", 500)
	got := clampRepoDescription(long)
	if n := len([]rune(got)); n > githubRepoDescriptionMaxLen {
		t.Errorf("clamped length = %d, want <= %d", n, githubRepoDescriptionMaxLen)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("expected ellipsis suffix on truncation, got %q", got[len(got)-5:])
	}

	multibyte := strings.Repeat("é", 400)
	if n := len([]rune(clampRepoDescription(multibyte))); n > githubRepoDescriptionMaxLen {
		t.Errorf("multibyte clamp length = %d, want <= %d", n, githubRepoDescriptionMaxLen)
	}
}
