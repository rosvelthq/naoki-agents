package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) Update(ctx context.Context, t ticket.Ticket) error {
	var creator any
	if t.CreatorAccountID != nil {
		creator = *t.CreatorAccountID
	}
	var assignedAgent any
	if t.AssignedAgentID != nil {
		assignedAgent = *t.AssignedAgentID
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

	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tickets SET
			status = $1,
			substatus = $2,
			name = $3,
			description = $4,
			priority = $5,
			confidence = $6,
			complexity = $7,
			creator_account_id = $8,
			assigned_agent_id = $9,
			due_date = $10,
			updated_at = $11
		 WHERE id = $12`,
		string(t.Status),
		t.Substatus,
		t.Name,
		t.Description,
		t.Priority,
		confidence,
		complexity,
		creator,
		assignedAgent,
		due,
		t.UpdatedAt,
		t.ID,
	)
	if err != nil {
		return fmt.Errorf("update ticket: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("ticket not found: %s", t.ID)
	}
	return nil
}
