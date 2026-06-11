package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) ListByTracker(ctx context.Context, ticketTrackerID string, offset, limit int) ([]ticket.Ticket, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT t.id, t.ticket_tracker_id, t.status, t.substatus, t.name, t.description, t.priority,
			t.confidence, t.complexity,
			t.creator_account_id, ta.agent_id, t.due_date, t.purpose, t.agentic,
			t.created_at, t.updated_at,
			count(*) OVER() AS total
		 FROM tkt_tickets t
		 LEFT JOIN tkt_ticket_agents ta ON ta.ticket_id = t.id
		 WHERE t.ticket_tracker_id = $1
		 ORDER BY t.created_at DESC, t.id
		 OFFSET $2 LIMIT NULLIF($3, 0)`,
		ticketTrackerID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query tickets: %w", err)
	}
	defer rows.Close()

	var items []ticket.Ticket
	var total int
	for rows.Next() {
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
		if err := rows.Scan(
			&rowID, &trackerID, &status, &substatus, &name, &description, &priority,
			&confidence, &complexity,
			&creator, &assignedAgent, &due, &purpose, &agentic,
			&createdAt, &updatedAt, &total,
		); err != nil {
			return nil, 0, fmt.Errorf("scan ticket: %w", err)
		}
		t := ticketFromScannable(rowID, trackerID, status, substatus, name, description, priority, confidence, complexity, creator, assignedAgent, due, purpose, agentic, createdAt, updatedAt)
		items = append(items, *t)
	}
	return items, total, rows.Err()
}
