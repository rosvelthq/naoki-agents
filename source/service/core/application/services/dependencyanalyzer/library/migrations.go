package library

import "regexp"

const migrationConflictConfidence = 0.85

var migrationKeywordRE = regexp.MustCompile(`(?i)(migration|supabase/migrations|schema change)`)

// MigrationMatch indicates a migration-related conflict with a peer.
type MigrationMatch struct {
	Confidence float64
	Reason     string
}

// DetectMigrationConflict scores migration overlap between dependent text and peer paths.
//
// Deprecated: v1 Supabase-oriented migration heuristic; not stack-agnostic (Nest, EF,
// Rails, Django, etc.). IP-438 replaces with repo-grounded schema analysis.
func DetectMigrationConflict(dependentText string, peerPaths []string) (MigrationMatch, bool) {
	if !migrationKeywordRE.MatchString(dependentText) {
		return MigrationMatch{}, false
	}
	for _, p := range peerPaths {
		if pathOverlaps("supabase/migrations/", map[string]struct{}{normalizePath(p): {}}) {
			return MigrationMatch{
				Confidence: migrationConflictConfidence,
				Reason:     "migration overlap with peer PR",
			}, true
		}
	}
	if migrationKeywordRE.MatchString(dependentText) && len(peerPaths) > 0 {
		return MigrationMatch{
			Confidence: migrationConflictConfidence,
			Reason:     "migration keyword with active peer changes",
		}, true
	}
	return MigrationMatch{}, false
}
