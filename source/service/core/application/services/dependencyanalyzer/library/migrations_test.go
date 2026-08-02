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

// The blocker that motivated this: "Use pnpm instead of npm" was held back
// because the evaluator's plan said "migration" while the peer had touched no
// migration at all. The keyword alone is not evidence — and the string must
// actually match migrationKeywordRE ("migrate" alone does not).
func TestDetectMigrationConflict_KeywordWithoutAMigratingPeer(t *testing.T) {
	if _, ok := library.DetectMigrationConflict(
		"migration: switch the project from npm to pnpm",
		[]string{".naoki/NAOKIFILE", "package.json", "tsconfig.json", ".nvmrc", "scripts/check.sh"},
	); ok {
		t.Fatal("blocked a peer that changed no migration")
	}
}

func TestDetectMigrationConflict_RecognisesOtherStacks(t *testing.T) {
	for _, path := range []string{
		"db/migrate/20260509120000_add_users.rb",              // Rails
		"prisma/migrations/20260509120000_init/migration.sql", // Prisma
		"apps/api/users/migrations/0002_alter_email.py",       // Django
		"src/Infrastructure/Migrations/20260509_Init.cs",      // EF Core
		"src/main/resources/db/migration/V3__add_index.sql",   // Flyway
		"alembic/versions/9a1b2c3d4e5f_add_users.py",          // Alembic
	} {
		if _, ok := library.DetectMigrationConflict("schema change for users", []string{path}); !ok {
			t.Errorf("did not recognise %q as a migration", path)
		}
	}
}

func TestDetectMigrationConflict_IgnoresLookalikePaths(t *testing.T) {
	for _, path := range []string{
		"docs/migration-guide.md",
		"src/migrate.ts",
		"internal/migrator/plan.go",
	} {
		if _, ok := library.DetectMigrationConflict("schema change for users", []string{path}); ok {
			t.Errorf("treated %q as a migration", path)
		}
	}
}

func TestDetectMigrationConflict_NeedsTheKeywordToo(t *testing.T) {
	if _, ok := library.DetectMigrationConflict(
		"rename the login button",
		[]string{"supabase/migrations/20260509_foo.sql"},
	); ok {
		t.Fatal("blocked a ticket whose text has nothing to do with the schema")
	}
}
