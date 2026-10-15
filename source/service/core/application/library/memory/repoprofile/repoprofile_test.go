package repoprofile_test

import (
	"testing"
	"time"

	"naokiagents/service/core/application/library/memory/repoprofile"
)

func TestStaleNeedsBothAMovedHeadAndAge(t *testing.T) {
	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	old := now.Add(-15 * 24 * time.Hour)
	recent := now.Add(-13 * 24 * time.Hour)
	for name, tc := range map[string]struct {
		anchor, head string
		created      time.Time
		want         bool
	}{
		"old, head moved":       {"a", "b", old, true},
		"old, same head":        {"a", "a", old, false},
		"recent, head moved":    {"a", "b", recent, false},
		"recent, same head":     {"a", "a", recent, false},
		"old, head unknown":     {"a", "", old, true},
		"recent, head unknown":  {"a", "", recent, false},
		"old, no anchor stored": {"", "b", old, true},
	} {
		if got := repoprofile.Stale(tc.anchor, tc.head, tc.created, now); got != tc.want {
			t.Errorf("%s: Stale = %v, want %v", name, got, tc.want)
		}
	}
}

func TestCatalogueIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range repoprofile.Sections {
		if seen[s.Key] || seen[s.Title] || s.Key == repoprofile.OverviewKey {
			t.Fatalf("duplicate or reserved section %+v", s)
		}
		seen[s.Key], seen[s.Title] = true, true
		if got, ok := repoprofile.ByTitle(s.Title); !ok || got.Key != s.Key {
			t.Fatalf("ByTitle(%q) = %+v, %v", s.Title, got, ok)
		}
		if got, ok := repoprofile.ByKey(s.Key); !ok || got.Title != s.Title {
			t.Fatalf("ByKey(%q) = %+v, %v", s.Key, got, ok)
		}
		if !repoprofile.IsProfile([]string{"node", s.Tag()}) || len(s.Tag()) > 40 {
			t.Fatalf("tag %q", s.Tag())
		}
	}
	if repoprofile.IsProfile([]string{"node", "profile"}) {
		t.Fatal("a plain tag is not a profile tag")
	}
	if repoprofile.IsProfile([]string{"profile:design_colors"}) || !repoprofile.IsObsolete([]string{"profile:design_colors"}) {
		t.Fatal("a former profile tag is not current")
	}
	if _, ok := repoprofile.ByTitle("conventions"); ok {
		t.Fatal("titles are exact")
	}
}
