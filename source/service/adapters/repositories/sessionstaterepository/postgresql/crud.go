package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Ensure(ctx context.Context, ticketID, chatThreadID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO tkt_session_state (
			organization_id, ticket_id, chat_thread_id
		) VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, ticket_id) DO NOTHING`,
		r.org.ID(), ticketID, chatThreadID,
	)
	if err != nil {
		return fmt.Errorf("ensure session state: %w", err)
	}
	return nil
}

func (r *Repository) SetThreadIDs(ctx context.Context, ticketID, chatThreadID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tkt_session_state
		 SET chat_thread_id = $3,
		     updated_at = now()
		 WHERE organization_id = $1 AND ticket_id = $2`,
		r.org.ID(), ticketID, chatThreadID,
	)
	if err != nil {
		return fmt.Errorf("set session thread ids: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("session thread ids rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("session state not found for ticket %s", ticketID)
	}
	return nil
}

func (r *Repository) SwitchChatThread(ctx context.Context, ticketID, fromThreadID, toThreadID, leaseID string) (bool, error) {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tkt_session_state
		 SET chat_thread_id = $3,
		     updated_at = now()
		 WHERE organization_id = $1 AND ticket_id = $2
		   AND chat_thread_id = $4 AND current_send_id = $5`,
		r.org.ID(), ticketID, toThreadID, fromThreadID, leaseID,
	)
	if err != nil {
		return false, fmt.Errorf("switch session chat thread: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("switch session chat thread rows affected: %w", err)
	}
	return n == 1, nil
}

func (r *Repository) IncrementTurnCount(ctx context.Context, ticketID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tkt_session_state
		 SET turn_count = turn_count + 1,
		     updated_at = now()
		 WHERE organization_id = $1 AND ticket_id = $2`,
		r.org.ID(), ticketID,
	)
	if err != nil {
		return fmt.Errorf("increment session turn count: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("session turn count rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("session state not found for ticket %s", ticketID)
	}
	return nil
}
