package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) GetByID(ctx context.Context, id string) (*ticket.Evaluation, error) {
	const q = `SELECT ` + cols + ` FROM ticket_evaluations WHERE id = $1`
	var (
		e          ticket.Evaluation
		verdict    string
		complexity sql.NullString
		source     string
		sourceRef  sql.NullString
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, id).Scan(
		&e.ID, &e.TicketID, &verdict, &complexity, &e.Confidence,
		&e.Summary, &e.Reasoning, &source, &sourceRef, &e.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket_evaluation: %w", err)
	}
	e.Verdict = ticket.EvaluationVerdict(verdict)
	if complexity.Valid {
		e.Complexity = ticket.ComplexityTier(complexity.String)
	}
	e.Source = ticket.EvaluationSource(source)
	if sourceRef.Valid {
		v := sourceRef.String
		e.SourceRef = &v
	}
	return &e, nil
}
