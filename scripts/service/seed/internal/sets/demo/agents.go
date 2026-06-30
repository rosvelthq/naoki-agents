package demo

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// seedAgent inserts the built-in "Naoki Fullstack" org agent row with a
// deterministic id. Plan 02's workable-ticket rule filters tickets by this
// exact UUID — keeping it stable across environments is the whole point.
func seedAgent(ctx context.Context, deps *wiring.Deps, orgID string) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO org_agents (id, organization_id, name, description, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, 'ACTIVE', now(), now())
		 ON CONFLICT (organization_id, id) DO NOTHING`,
		FullstackAgentID, orgID, FullstackAgentName,
		"Default fullstack coding agent. Assigned on demo tickets so the plan-02 workable rule picks them up.",
	)
	if err != nil {
		return fmt.Errorf("insert org agent: %w", err)
	}
	return nil
}
