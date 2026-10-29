package demo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// seedTicket creates the demo todo-list ticket in TO_DO status, assigned to
// the Naoki Fullstack agent. Ticket names are not UNIQUE in the schema; for
// the demo set we treat (tracker_id, name) as the natural key.
func seedTicket(ctx context.Context, deps *wiring.Deps, orgID, trackerID, accountID string) error {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM tkt_tickets WHERE ticket_tracker_id = $1 AND name = $2 LIMIT 1`,
		trackerID, TicketName,
	).Scan(&id)
	switch {
	case err == nil:
		_, err = deps.DB.ExecContext(ctx,
			`UPDATE tkt_tickets SET status = 'TO_DO', updated_at = now()
			 WHERE id = $1 AND status <> 'TO_DO'`,
			id,
		)
		if err != nil {
			return fmt.Errorf("refresh ticket state: %w", err)
		}
		return ensureTicketAgent(ctx, deps, orgID, id)
	case errors.Is(err, sql.ErrNoRows):
	default:
		return fmt.Errorf("select ticket: %w", err)
	}

	err = deps.DB.QueryRowContext(ctx,
		`INSERT INTO tkt_tickets (
		    organization_id, ticket_tracker_id, status, substatus, name, description, priority,
		    creator_account_id, created_at, updated_at
		 ) VALUES ($1, $2, 'TO_DO', '', $3, $4, 1, $5, now(), now())
		 RETURNING id`,
		orgID, trackerID, TicketName, TicketDescription, accountID,
	).Scan(&id)
	if err != nil {
		return fmt.Errorf("insert ticket: %w", err)
	}
	return ensureTicketAgent(ctx, deps, orgID, id)
}

func ensureTicketAgent(ctx context.Context, deps *wiring.Deps, orgID, ticketID string) error {
	_, err := deps.DB.ExecContext(ctx,
		`INSERT INTO tkt_ticket_agents (organization_id, ticket_id, agent_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (organization_id, ticket_id) DO UPDATE SET agent_id = EXCLUDED.agent_id`,
		orgID, ticketID, FullstackAgentID,
	)
	if err != nil {
		return fmt.Errorf("set ticket agent: %w", err)
	}
	return nil
}
