package demo

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// seedAgent inserts the built-in "Naoki Fullstack" agent row with a
// deterministic id. Plan 02's workable-ticket rule filters tickets by this
// exact UUID — keeping it stable across environments is the whole point.
func seedAgent(ctx context.Context, deps *wiring.Deps) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO tkt_agents (id, name, description, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())
		 ON CONFLICT (id) DO NOTHING`,
		FullstackAgentID,
		FullstackAgentName,
		"Default fullstack coding agent. Assigned on demo tickets so the plan-02 workable rule picks them up.",
	)
	if err != nil {
		return fmt.Errorf("insert agent: %w", err)
	}
	return nil
}
