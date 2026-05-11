package vcs

import "time"

// Repository is the provider-native identity of a repo under an installation.
// It is the FK target for any per-repo data (links, virtual NAOKIFILEs,
// future per-repo settings/metrics). One row per (installation, repository_rid).
//
// FullName is a denormalized snapshot refreshed on Upsert; the authoritative
// source remains the provider, but local consumers read it directly to avoid
// an extra round-trip per request.
//
// DefaultBranch is NOT persisted on this row — it lives on
// vcs_repository_links (per-project working branch). It is hydrated as a
// convenience by repository reads via JOIN to the earliest link, so consumers
// that need a representative branch (push-event evaluation, snapshot fetch)
// keep working without an extra query. Empty when the repo has no links yet.
type Repository struct {
	ID             string
	InstallationID string
	// InstallationRID is the provider-native installation id (GitHub's
	// numeric installations.id, as string). Hydrated via JOIN; consumed by
	// the VCSProviderRegistry which keys on the provider id, not our UUID.
	InstallationRID string
	RepositoryRID   int64
	FullName        string
	DefaultBranch   string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
