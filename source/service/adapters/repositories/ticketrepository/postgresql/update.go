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

	var purpose any
	if t.Purpose != "" && t.Purpose != ticket.PurposeImplementation {
		purpose = string(t.Purpose)
	}

	var agentic any
	if t.Agentic != nil {
		agentic = string(*t.Agentic)
	}

	substatus := t.Substatus
	if substatus == "" {
		substatus = string(t.Status)
	}

	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tkt_tickets SET
			status = $1,
			substatus = $2,
			agentic = $3,
			name = $4,
			description = $5,
			priority = $6,
			confidence = $7,
			complexity = $8,
			creator_account_id = $9,
			assigned_agent_id = $10,
			due_date = $11,
			purpose = $12,
			updated_at = $13
		 WHERE id = $14`,
		string(t.Status),
		substatus,
		agentic,
		t.Name,
		t.Description,
		t.Priority,
		confidence,
		complexity,
		creator,
		assignedAgent,
		due,
		purpose,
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
