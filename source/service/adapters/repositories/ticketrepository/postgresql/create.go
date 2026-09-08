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

	kind := string(t.Kind)
	if kind == "" {
		kind = string(ticket.KindStandard)
	}
	activeValueTarget := t.ActiveValueTarget
	if activeValueTarget == "" {
		activeValueTarget = "development"
	}
	activeRunMode := t.ActiveRunMode
	if activeRunMode == "" {
		activeRunMode = "run"
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tkt_tickets (
			organization_id, ticket_tracker_id, kind, status, substatus, agentic,
			name, description, priority,
			confidence, effort,
			creator_account_id, due_date, purpose,
			active_value_target, active_run_mode,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
		)
		RETURNING id`,
		r.org.ID(),
		t.TicketTrackerID,
		kind,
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
		t.CreatedAt,
		t.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket: %w", err)
	}
	return id, nil
}
