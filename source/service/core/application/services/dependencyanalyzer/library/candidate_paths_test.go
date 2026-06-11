package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
)

func TestCandidatePaths_FromDescription(t *testing.T) {
	got := library.CandidatePaths("touch internal/foo.go and docs/readme.md", nil)
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestCandidatePaths_MigrationHint(t *testing.T) {
	got := library.CandidatePaths("needs a supabase migration for schema change", nil)
	found := false
	for _, p := range got {
		if p == "supabase/migrations/" {
			found = true
		}
	}
	if !found {
		t.Fatalf("got %v, want supabase/migrations/", got)
	}
}
