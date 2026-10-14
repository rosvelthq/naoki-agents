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
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT t.id, t.organization_id, t.ticket_tracker_id, t.kind, t.status, t.substatus, t.name, t.description, t.priority,
			t.confidence, t.effort,
			t.creator_account_id, ta.agent_id, t.due_date, t.purpose, t.agentic,
			t.active_value_target, t.active_run_mode,
			t.origin_thread_id, t.origin_position,
			t.created_at, t.updated_at
		 FROM tkt_tickets t
		 LEFT JOIN tkt_ticket_agents ta ON ta.organization_id = t.organization_id AND ta.ticket_id = t.id
		 WHERE t.organization_id = $1 AND t.id = $2`,
		r.org.ID(), id,
	).Scan(
		&rowID, &organizationID, &trackerID, &kind, &status, &substatus, &name, &description, &priority,
		&confidence, &effort,
		&creator, &assignedAgent, &due, &purpose, &agentic,
		&activeValueTarget, &activeRunMode,
		&originThread, &originPosition,
		&createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket: %w", err)
	}
	return ticketFromScannable(rowID, organizationID, trackerID, kind, status, substatus, name, description, priority, confidence, effort, creator, assignedAgent, due, purpose, agentic, activeValueTarget, activeRunMode, originThread, originPosition, createdAt, updatedAt), nil
}
