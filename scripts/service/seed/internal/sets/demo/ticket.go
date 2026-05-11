package demo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// seedTicket creates the demo todo-list ticket in TODO status, assigned to
// the Naoki Fullstack agent. Ticket names are not UNIQUE in the schema; for
// the demo set we treat (tracker_id, name) as the natural key.
func seedTicket(ctx context.Context, deps *wiring.Deps, trackerID, accountID string) error {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM tkt_tickets WHERE ticket_tracker_id = $1 AND name = $2 LIMIT 1`,
		trackerID, TicketName,
	).Scan(&id)
	switch {
	case err == nil:
		// Already present. Make sure status and agent assignment are current —
		// a partially-completed previous run could have left either stale.
		_, err = deps.DB.ExecContext(ctx,
			`UPDATE tkt_tickets
			 SET status = 'TODO', assigned_agent_id = $2, updated_at = now()
			 WHERE id = $1 AND (status <> 'TODO' OR assigned_agent_id IS DISTINCT FROM $2)`,
			id, FullstackAgentID,
		)
		if err != nil {
			return fmt.Errorf("refresh ticket state: %w", err)
		}
		return nil
	case errors.Is(err, sql.ErrNoRows):
		// Insert fresh below.
	default:
		return fmt.Errorf("select ticket: %w", err)
	}

	_, err = deps.DB.ExecContext(ctx,
		`INSERT INTO tkt_tickets (
		    ticket_tracker_id, status, substatus, name, description, priority,
		    creator_account_id, assigned_agent_id, created_at, updated_at
		 ) VALUES ($1, 'TODO', '', $2, $3, 1, $4, $5, now(), now())`,
		trackerID, TicketName, TicketDescription, accountID, FullstackAgentID,
	)
	if err != nil {
		return fmt.Errorf("insert ticket: %w", err)
	}
	return nil
}
