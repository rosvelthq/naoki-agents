package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) Create(ctx context.Context, t ticket.Ticket) (string, error) {
	var creator any
	if t.CreatorAccountID != nil {
		creator = *t.CreatorAccountID
	}
	var due any
	if t.DueDate != nil {
		due = *t.DueDate
	}
	var confidence any
	if t.Confidence != nil {
		confidence = *t.Confidence
	}
	var complexity any
	if t.Complexity != nil {
		complexity = string(*t.Complexity)
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tickets (
			ticket_tracker_id, status, substatus, name, description, priority,
			confidence, complexity,
			creator_account_id, due_date, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id`,
		t.TicketTrackerID,
		string(t.Status),
		t.Substatus,
		t.Name,
		t.Description,
		t.Priority,
		confidence,
		complexity,
		creator,
		due,
		t.CreatedAt,
		t.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket: %w", err)
	}
	return id, nil
}
