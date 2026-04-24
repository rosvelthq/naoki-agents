package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) Create(ctx context.Context, e ticket.Evaluation) (string, error) {
	const q = `
		INSERT INTO ticket_evaluations
			(ticket_id, verdict, complexity, confidence, summary, reasoning, source, source_ref)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`
	var complexity sql.NullString
	if e.Complexity != "" {
		complexity = sql.NullString{String: string(e.Complexity), Valid: true}
	}
	source := e.Source
	if source == "" {
		source = ticket.EvaluationSourceAutomated
	}
	var sourceRef sql.NullString
	if e.SourceRef != nil {
		sourceRef = sql.NullString{String: *e.SourceRef, Valid: true}
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q,
		e.TicketID, string(e.Verdict), complexity, e.Confidence,
		e.Summary, e.Reasoning, string(source), sourceRef,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket_evaluation: %w", err)
	}
	return id, nil
}
