package library

import "regexp"

const migrationConflictConfidence = 0.85

var migrationKeywordRE = regexp.MustCompile(`(?i)(migration|supabase/migrations|schema change)`)

// migrationPathRE recognises where the common toolchains keep migrations: a
// "migration(s)" or "migrate" directory anywhere in the path — Supabase,
// Prisma, Django, EF Core, Flyway, golang-migrate, Rails' db/migrate — plus
// Alembic, which files its revisions under versions/ instead.
var migrationPathRE = regexp.MustCompile(`(?i)(^|/)(migrations?|migrate)/|(^|/)alembic/versions/`)

// MigrationMatch indicates a migration-related conflict with a peer.
type MigrationMatch struct {
	Confidence float64
	Reason     string
}

// DetectMigrationConflict scores migration overlap between dependent text and peer paths.
//
// Both halves are required: the word in the text, and a peer that is actually
// touching a migration. It used to block on the keyword alone as long as the
// peer had changed any file at all, which read as "somebody said migration
// nearby, hold everything". The ticket "Use pnpm instead of npm" was blocked
// that way against a peer whose diff was .naoki/NAOKIFILE, package.json,
// tsconfig.json, .nvmrc and a script — no migration anywhere. The text corpus
// includes the evaluator's plan, not just what a human wrote, so the word
// arrives on its own more often than one would guess.
//
// Deprecated: v1 keyword+path heuristic. Peer paths are stack-agnostic now, but
// the text half is still English keyword matching, not repo-grounded schema
// analysis. IP-438 replaces this.
func DetectMigrationConflict(dependentText string, peerPaths []string) (MigrationMatch, bool) {
	if !migrationKeywordRE.MatchString(dependentText) {
		return MigrationMatch{}, false
	}
	for _, p := range peerPaths {
		if path := normalizePath(p); path != "" && migrationPathRE.MatchString(path) {
			return MigrationMatch{
				Confidence: migrationConflictConfidence,
				Reason:     "migration overlap with peer PR",
			}, true
		}
	}
	return MigrationMatch{}, false
}
