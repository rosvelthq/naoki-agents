package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/ticketdecomposition"
)

func (r *Repository) Create(ctx context.Context, a ticketdecomposition.Attempt) (string, error) {
	const q = `
		INSERT INTO ticket_decompositions
			(parent_ticket_id, job_id, summary, reasoning, child_ticket_ids, source, source_ref)
		VALUES ($1, $2, $3, $4, $5::uuid[], $6, $7)
		RETURNING id`

	source := a.Source
	if source == "" {
		source = ticketdecomposition.SourceAutomated
	}
	var sourceRef sql.NullString
	if a.SourceRef != nil {
		sourceRef = sql.NullString{String: *a.SourceRef, Valid: true}
	}
	children := a.ChildTicketIDs
	if children == nil {
		children = []string{}
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q,
		a.ParentTicketID, a.JobID, a.Summary, a.Reasoning,
		pq.Array(children), string(source), sourceRef,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket_decomposition: %w", err)
	}
	return id, nil
}
