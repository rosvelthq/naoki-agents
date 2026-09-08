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
	var due any
	if t.DueDate != nil {
		due = *t.DueDate
	}
	var confidence any
	if t.Confidence != nil {
		confidence = *t.Confidence
	}
	var effort any
	if t.Effort != nil {
		effort = string(*t.Effort)
	}

	var purpose any
	if t.Purpose != "" && t.Purpose != ticket.PurposeImplementation {
		purpose = string(t.Purpose)
	}

	var agentic any
	if t.Agentic != nil && string(*t.Agentic) != "" {
		agentic = string(*t.Agentic)
	}

	substatus := t.Substatus
	if substatus == "" {
		substatus = string(t.Status)
	}

	activeValueTarget := t.ActiveValueTarget
	if activeValueTarget == "" {
		activeValueTarget = "development"
	}
	activeRunMode := t.ActiveRunMode
	if activeRunMode == "" {
		activeRunMode = "run"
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
			effort = $8,
			creator_account_id = $9,
			due_date = $10,
			purpose = $11,
			active_value_target = $12,
			active_run_mode = $13,
			updated_at = $14
		 WHERE organization_id = $15 AND id = $16`,
		string(t.Status),
		substatus,
		agentic,
		t.Name,
		t.Description,
		t.Priority,
		confidence,
		effort,
		creator,
		due,
		purpose,
		activeValueTarget,
		activeRunMode,
		t.UpdatedAt,
		r.org.ID(),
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
