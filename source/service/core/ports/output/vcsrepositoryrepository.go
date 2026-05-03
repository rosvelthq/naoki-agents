package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSRepositoryRepository persists provider-native repo identity rows.
// Reads hydrate Repository.DefaultBranch via JOIN to the earliest
// vcs_repository_links row — the column itself lives on the link table
// (per-project working branch). Writes only refresh the identity snapshot
// (full_name).
type VCSRepositoryRepository interface {
	GetByID(ctx context.Context, id string) (*vcs.Repository, error)

	GetByInstallationAndRID(ctx context.Context, installationID string, repositoryRID int64) (*vcs.Repository, error)

	// Upsert inserts a new row or refreshes the snapshot fields (full_name,
	// updated_at) of an existing row matched by (installation_id,
	// repository_rid). Returns the persisted row with DefaultBranch
	// hydrated from the link table.
	Upsert(ctx context.Context, r vcs.Repository) (*vcs.Repository, error)

	ListByInstallation(ctx context.Context, installationID string) ([]vcs.Repository, error)
}
