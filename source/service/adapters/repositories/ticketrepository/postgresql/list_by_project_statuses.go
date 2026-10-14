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
		`SELECT t.id, t.organization_id, t.ticket_tracker_id, t.kind, t.status, t.substatus, t.name, t.description, t.priority,
			t.confidence, t.effort,
			t.creator_account_id, ta.agent_id, t.due_date, t.purpose, t.agentic,
			t.active_value_target, t.active_run_mode,
			t.origin_thread_id, t.origin_position,
			t.created_at, t.updated_at
		 FROM tkt_tickets t
		 JOIN tkt_trackers tr ON t.organization_id = tr.organization_id AND t.ticket_tracker_id = tr.id
		 LEFT JOIN tkt_ticket_agents ta ON ta.organization_id = t.organization_id AND ta.ticket_id = t.id
		 WHERE t.organization_id = $1 AND tr.project_id = $2 AND t.status = ANY($3)
		 ORDER BY t.created_at DESC, t.id`,
		r.org.ID(), projectID, pq.Array(statusStrs),
	)
	if err != nil {
		return nil, fmt.Errorf("query tickets by project and statuses: %w", err)
	}
	defer rows.Close()

	var items []ticket.Ticket
	for rows.Next() {
		var (
			rowID, organizationID, trackerID, kind, status, substatus, name, description string
			priority                                                                     int
			confidence                                                                   sql.NullInt64
			effort                                                                       sql.NullString
			creator                                                                      sql.NullString
			assignedAgent                                                                sql.NullString
			due                                                                          sql.NullTime
			purpose                                                                      sql.NullString
			agentic                                                                      sql.NullString
			activeValueTarget, activeRunMode                                             string
			originThread                                                                 sql.NullString
			originPosition                                                               sql.NullInt64
			createdAt, updatedAt                                                         time.Time
		)
		if err := rows.Scan(
			&rowID, &organizationID, &trackerID, &kind, &status, &substatus, &name, &description, &priority,
			&confidence, &effort,
			&creator, &assignedAgent, &due, &purpose, &agentic,
			&activeValueTarget, &activeRunMode,
			&originThread, &originPosition,
			&createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ticket: %w", err)
		}
		t := ticketFromScannable(rowID, organizationID, trackerID, kind, status, substatus, name, description, priority, confidence, effort, creator, assignedAgent, due, purpose, agentic, activeValueTarget, activeRunMode, originThread, originPosition, createdAt, updatedAt)
		items = append(items, *t)
	}
	return items, rows.Err()
}

// ListByProjectAndKind returns tickets for a project filtered by kind.
func (r *Repository) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT t.id, t.organization_id, t.ticket_tracker_id, t.kind, t.status, t.substatus, t.name, t.description, t.priority,
			t.confidence, t.effort,
			t.creator_account_id, ta.agent_id, t.due_date, t.purpose, t.agentic,
			t.active_value_target, t.active_run_mode,
			t.origin_thread_id, t.origin_position,
			t.created_at, t.updated_at,
			count(*) OVER() AS total
		 FROM tkt_tickets t
		 JOIN tkt_trackers tr ON t.organization_id = tr.organization_id AND t.ticket_tracker_id = tr.id
		 LEFT JOIN tkt_ticket_agents ta ON ta.organization_id = t.organization_id AND ta.ticket_id = t.id
		 WHERE t.organization_id = $1 AND tr.project_id = $2 AND t.kind = $3
		 ORDER BY t.updated_at DESC, t.id
		 OFFSET $4 LIMIT NULLIF($5, 0)`,
		r.org.ID(), projectID, string(kind), offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query tickets by project and kind: %w", err)
	}
	defer rows.Close()

	var items []ticket.Ticket
	var total int
	for rows.Next() {
		var (
			rowID, organizationID, trackerID, k, status, substatus, name, description string
			priority                                                                  int
			confidence                                                                sql.NullInt64
			effort                                                                    sql.NullString
			creator                                                                   sql.NullString
			assignedAgent                                                             sql.NullString
			due                                                                       sql.NullTime
			purpose                                                                   sql.NullString
			agentic                                                                   sql.NullString
			activeValueTarget, activeRunMode                                          string
			originThread                                                              sql.NullString
			originPosition                                                            sql.NullInt64
			createdAt, updatedAt                                                      time.Time
		)
		if err := rows.Scan(
			&rowID, &organizationID, &trackerID, &k, &status, &substatus, &name, &description, &priority,
			&confidence, &effort,
			&creator, &assignedAgent, &due, &purpose, &agentic,
			&activeValueTarget, &activeRunMode,
			&originThread, &originPosition,
			&createdAt, &updatedAt, &total,
		); err != nil {
			return nil, 0, fmt.Errorf("scan ticket: %w", err)
		}
		t := ticketFromScannable(rowID, organizationID, trackerID, k, status, substatus, name, description, priority, confidence, effort, creator, assignedAgent, due, purpose, agentic, activeValueTarget, activeRunMode, originThread, originPosition, createdAt, updatedAt)
		items = append(items, *t)
	}
	return items, total, rows.Err()
}
