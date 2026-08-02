package workbench

import (
	"context"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// ApplyOrgFixture applies one org fixture (account, org, projects, tickets, repo links).
// Exported for dependent seed sets such as environmentlab and yasuilab.
func ApplyOrgFixture(ctx context.Context, deps *wiring.Deps, t OrgFixture) error {
	return applyOrgFixture(ctx, deps, t)
}

// EnsureGitHubInstallation upserts the pinned naoki-private-repos GitHub App
// installation so dependent seed sets can link repos without running the full
// workbench catalog first.
func EnsureGitHubInstallation(ctx context.Context, deps *wiring.Deps) error {
	return ensureGitHubInstallation(ctx, deps)
}
