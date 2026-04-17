package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSAppClient performs App-level (not installation-scoped) calls against a
// VCS provider. Used to verify installation metadata server-side after the
// install callback — never trust the client for these fields.
type VCSAppClient interface {
	// GetInstallation fetches the installation identified by externalID using
	// the App's own credentials (e.g. JWT for GitHub Apps) and returns a fully
	// populated record with verified account data. The returned ID will be empty
	// (the row id is assigned on Upsert).
	GetInstallation(ctx context.Context, externalID string) (*vcs.Installation, error)
}
