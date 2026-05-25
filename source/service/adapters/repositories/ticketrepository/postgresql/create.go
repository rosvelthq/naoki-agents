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

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tkt_tickets (
			ticket_tracker_id, status, substatus, agentic,
			name, description, priority,
			confidence, complexity,
			creator_account_id, assigned_agent_id, due_date, purpose,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id`,
		t.TicketTrackerID,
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
		t.CreatedAt,
		t.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket: %w", err)
	}
	return id, nil
}
