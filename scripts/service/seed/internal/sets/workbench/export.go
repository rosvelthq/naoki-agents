package workbench

import (
	"context"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// ApplyOrgFixture applies one org fixture (account, org, projects, tickets, repo links).
// Exported for dependent seed sets such as environmentlab.
func ApplyOrgFixture(ctx context.Context, deps *wiring.Deps, t OrgFixture) error {
	return applyOrgFixture(ctx, deps, t)
}
