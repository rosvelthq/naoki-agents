package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
)

func TestDetectMigrationConflict(t *testing.T) {
	got, ok := library.DetectMigrationConflict("add supabase migration for users", []string{"supabase/migrations/20260509_foo.sql"})
	if !ok || got.Confidence != 0.85 {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}
