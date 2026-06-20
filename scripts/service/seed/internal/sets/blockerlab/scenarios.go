package blockerlab

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

const (
	orgAlajuela        = "Alajuela"
	projectKanbanBoard = "Kanban Board"

	// Canonical workbench fixture ticket names (Alajuela / Kanban Board).
	ticketAuthDesignName = "Design the auth module for nsb-kanban-backend (token issuance + middleware)"
	ticketAuthRateName   = "Design rate limiting at the nsb-kanban-backend auth boundary"

	// FullstackAgentID matches source/service/core/domain/agent.FullstackAgentID.
	fullstackAgentID = "00000000-0000-4000-8000-00000000a401"

	statusToDo = "TO_DO"
)

var errNotFound = errors.New("blockerlab: not found")

func isNotFound(err error) bool {
	return errors.Is(err, errNotFound) || errors.Is(err, sql.ErrNoRows)
}

// applyTextualReference stages the IP-191 auth design → rate limit scenario:
//   - both peer tickets in TO_DO (board stays on TODO)
//   - dependent assigned to Naoki Fullstack
//   - TICKETS_EVALUATION enqueued on the dependent
//
// When workers run, evaluation WireOnStart detects the textual reference,
// persists BLOCKED_BY, and blocks the dependent (BLOCKED + agentic=DEPENDENCY)
// while the auth design ticket remains open.
func applyTextualReference(ctx context.Context, deps *wiring.Deps) error {
	orgID, err := lookupOrgID(ctx, deps, orgAlajuela)
	if err != nil {
		return fmt.Errorf("organization %q: %w", orgAlajuela, err)
	}
	if err := ensureOrgAgent(ctx, deps, orgID); err != nil {
		return err
	}

	projectID, err := lookupProjectID(ctx, deps, orgAlajuela, projectKanbanBoard)
	if err != nil {
		return fmt.Errorf("project: %w", err)
	}

	blockerID, err := lookupTicketInProject(ctx, deps, projectKanbanBoard, ticketAuthDesignName)
	if err != nil {
		return fmt.Errorf("blocker ticket: %w", err)
	}
	dependentID, err := lookupTicketInProject(ctx, deps, projectKanbanBoard, ticketAuthRateName)
	if err != nil {
		return fmt.Errorf("dependent ticket: %w", err)
	}

	if err := clearBlockedByRelation(ctx, deps, dependentID, blockerID); err != nil {
		return err
	}
	if err := setTicketStatus(ctx, deps, blockerID, statusToDo); err != nil {
		return fmt.Errorf("blocker status: %w", err)
	}
	if err := setTicketStatus(ctx, deps, dependentID, statusToDo); err != nil {
		return fmt.Errorf("dependent status: %w", err)
	}
	if err := ensureTicketAgent(ctx, deps, orgID, dependentID, fullstackAgentID); err != nil {
		return fmt.Errorf("dependent agent: %w", err)
	}
	if err := enqueueEvaluationJob(ctx, deps, dependentID, projectID); err != nil {
		return fmt.Errorf("enqueue evaluation: %w", err)
	}
	return nil
}

func lookupOrgID(ctx context.Context, deps *wiring.Deps, name string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM org_organizations WHERE name = $1 LIMIT 1`, name,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: organization %q", errNotFound, name)
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func lookupTicketInProject(ctx context.Context, deps *wiring.Deps, projectName, ticketName string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT t.id
		   FROM tkt_tickets t
		   JOIN tkt_trackers tr ON tr.id = t.ticket_tracker_id
		   JOIN prj_projects p ON p.id = tr.project_id
		  WHERE p.name = $1 AND t.name = $2
		  LIMIT 1`,
		projectName, ticketName,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: ticket %q in project %q", errNotFound, ticketName, projectName)
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func setTicketStatus(ctx context.Context, deps *wiring.Deps, ticketID, status string) error {
	res, err := deps.DB.ExecContext(ctx,
		`UPDATE tkt_tickets SET status = $2, updated_at = now() WHERE id = $1`,
		ticketID, status,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: ticket id %q", errNotFound, ticketID)
	}
	return nil
}

func ensureOrgAgent(ctx context.Context, deps *wiring.Deps, orgID string) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO org_agents (id, organization_id, name, description, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, 'ACTIVE', now(), now())
		 ON CONFLICT (id) DO NOTHING`,
		fullstackAgentID, orgID, "Naoki Fullstack",
		"Default fullstack coding agent.",
	)
	if err != nil {
		return fmt.Errorf("org agent: %w", err)
	}
	return nil
}

func ensureTicketAgent(ctx context.Context, deps *wiring.Deps, orgID, ticketID, agentID string) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO tkt_ticket_agents (organization_id, ticket_id, agent_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (ticket_id) DO UPDATE SET agent_id = EXCLUDED.agent_id`,
		orgID, ticketID, agentID,
	)
	if err != nil {
		return fmt.Errorf("ticket agent: %w", err)
	}
	return nil
}
