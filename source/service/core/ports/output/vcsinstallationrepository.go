package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSInstallationRepository persists the global catalog of VCS App installations.
//
// The catalog is not organization-scoped. Writes only happen after the provider
// confirms an install (callback with valid state, or signed webhook).
// There is no "list by organization" query — the only authorized access path is via
// per-user OAuth (see plan 07).
type VCSInstallationRepository interface {
	// Upsert inserts or updates an installation keyed by (Provider, InstallationRID),
	// returning the row id. Used by both the install callback and webhook handler.
	Upsert(ctx context.Context, inst vcs.Installation) (string, error)

	// GetByInstallationRID returns the installation for (provider, installationRID),
	// or nil if not found.
	GetByInstallationRID(ctx context.Context, provider vcs.ProviderKind, installationRID string) (*vcs.Installation, error)

	// GetByID looks up an installation by row id.
	GetByID(ctx context.Context, id string) (*vcs.Installation, error)

	// Remove deletes the installation row. Webhook-driven uninstall typically
	// updates Status to "deleted" via Upsert instead.
	Remove(ctx context.Context, id string) error
}
