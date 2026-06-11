package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) ListByProjectAndStatuses(ctx context.Context, projectID string, statuses []ticket.Status) ([]ticket.Ticket, error) {
	statusStrs := make([]string, len(statuses))
	for i, s := range statuses {
		statusStrs[i] = string(s)
	}

	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT t.id, t.ticket_tracker_id, t.status, t.substatus, t.name, t.description, t.priority,
			t.confidence, t.complexity,
			t.creator_account_id, ta.agent_id, t.due_date, t.purpose, t.agentic,
			t.created_at, t.updated_at
		 FROM tkt_tickets t
		 JOIN tkt_trackers tr ON t.ticket_tracker_id = tr.id
		 LEFT JOIN tkt_ticket_agents ta ON ta.ticket_id = t.id
		 WHERE tr.project_id = $1 AND t.status = ANY($2)
		 ORDER BY t.created_at DESC, t.id`,
		projectID, pq.Array(statusStrs),
	)
	if err != nil {
		return nil, fmt.Errorf("query tickets by project and statuses: %w", err)
	}
	defer rows.Close()

	var items []ticket.Ticket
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
			&createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ticket: %w", err)
		}
		t := ticketFromScannable(rowID, trackerID, status, substatus, name, description, priority, confidence, complexity, creator, assignedAgent, due, purpose, agentic, createdAt, updatedAt)
		items = append(items, *t)
	}
	return items, rows.Err()
}
