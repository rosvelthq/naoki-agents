// Package demo is the UOne demo org seed (plan 01): one user, one org,
// one project, one tracker, one ticket assigned to the built-in "Naoki
// Fullstack" agent, one linked repository.
//
// Each step is idempotent — re-running against the same DB is a no-op.
package demo

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/registry"
	"naokiagents/scripts/service-seed/internal/wiring"
)

const (
	DemoEmail    = "user1@example.com"
	DemoPassword = "user1@example.com"

	OrgName      = "UOne"
	ProjectName  = "UOne Project"
	TrackerName  = "UOne Tracker"
	TrackerAlias = "uone"

	TicketName        = "Do a todo list app with crud"
	TicketDescription = `Build a simple todo list web app with CRUD.

Acceptance criteria:
- Users can create, read, update, and delete todo items.
- Todos persist across page reloads.
- Minimal UI: list, add form, per-item edit/delete controls.`

	// FullstackAgentID matches source/service/core/domain/agent.FullstackAgentID.
	// Duplicated as a string literal here so the seeder module does not pull in
	// service-package transitive deps (see go.mod rationale in README.md).
	FullstackAgentID   = "00000000-0000-4000-8000-00000000a401"
	FullstackAgentName = "Naoki Fullstack"
)

type set struct{}

func (set) Name() string { return "demo" }

func (s set) Seed(ctx context.Context, deps *wiring.Deps) error {
	accountID, err := seedUser(ctx, deps)
	if err != nil {
		return fmt.Errorf("user: %w", err)
	}
	orgID, err := seedOrganization(ctx, deps, accountID)
	if err != nil {
		return fmt.Errorf("organization: %w", err)
	}
	projectID, err := seedProject(ctx, deps, orgID)
	if err != nil {
		return fmt.Errorf("project: %w", err)
	}
	trackerID, err := seedTracker(ctx, deps, orgID, projectID)
	if err != nil {
		return fmt.Errorf("tracker: %w", err)
	}
	if err := seedAgent(ctx, deps, orgID); err != nil {
		return fmt.Errorf("agent: %w", err)
	}
	if err := seedTicket(ctx, deps, orgID, trackerID, accountID); err != nil {
		return fmt.Errorf("ticket: %w", err)
	}
	return nil
}

func init() {
	registry.Register(set{})
}
