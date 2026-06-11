package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) GetByID(ctx context.Context, id string) (*ticket.Ticket, error) {
	var (
		rowID, trackerID, status, substatus, name, description string
		priority                                               int
		confidence                                             sql.NullInt64
		complexity                                             sql.NullString
		creator                                                sql.NullString
		assignedAgent                                          sql.NullString
		due                                                    sql.NullTime
		purpose                                                sql.NullString
		agentic                                                sql.NullString
		createdAt, updatedAt                                   time.Time
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT t.id, t.ticket_tracker_id, t.status, t.substatus, t.name, t.description, t.priority,
			t.confidence, t.complexity,
			t.creator_account_id, ta.agent_id, t.due_date, t.purpose, t.agentic,
			t.created_at, t.updated_at
		 FROM tkt_tickets t
		 LEFT JOIN tkt_ticket_agents ta ON ta.ticket_id = t.id
		 WHERE t.id = $1`,
		id,
	).Scan(
		&rowID, &trackerID, &status, &substatus, &name, &description, &priority,
		&confidence, &complexity,
		&creator, &assignedAgent, &due, &purpose, &agentic, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket: %w", err)
	}
	return ticketFromScannable(rowID, trackerID, status, substatus, name, description, priority, confidence, complexity, creator, assignedAgent, due, purpose, agentic, createdAt, updatedAt), nil
}
