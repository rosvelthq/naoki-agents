package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/ticketdecomposition"
)

func (r *Repository) GetLatestForParent(ctx context.Context, parentTicketID string) (*ticketdecomposition.Attempt, error) {
	const q = `SELECT ` + cols + `
		FROM ticket_decompositions
		WHERE parent_ticket_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 1`

	var (
		a         ticketdecomposition.Attempt
		children  pq.StringArray
		source    string
		sourceRef sql.NullString
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, parentTicketID).Scan(
		&a.ID, &a.ParentTicketID, &a.JobID, &a.Summary, &a.Reasoning,
		&children, &source, &sourceRef, &a.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket_decomposition: %w", err)
	}
	a.ChildTicketIDs = []string(children)
	a.Source = ticketdecomposition.Source(source)
	if sourceRef.Valid {
		v := sourceRef.String
		a.SourceRef = &v
	}
	return &a, nil
}
