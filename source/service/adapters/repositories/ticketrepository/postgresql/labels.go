package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) AddLabel(ctx context.Context, ticketID, label string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO tkt_labels (organization_id, ticket_id, label, created_at)
		 VALUES ($1, $2, $3, now())`,
		r.org.ID(), ticketID, label,
	)
	if err != nil {
		return fmt.Errorf("add label: %w", err)
	}
	return nil
}

func (r *Repository) RemoveLabel(ctx context.Context, ticketID, label string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM tkt_labels WHERE organization_id = $1 AND ticket_id = $2 AND label = $3`,
		r.org.ID(), ticketID, label,
	)
	if err != nil {
		return fmt.Errorf("remove label: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("label not found")
	}
	return nil
}

func (r *Repository) ListLabels(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Label, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT organization_id, ticket_id, label, created_at, count(*) OVER() AS total
		 FROM tkt_labels
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY label
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query labels: %w", err)
	}
	defer rows.Close()

	var items []ticket.Label
	var total int
	for rows.Next() {
		var (
			orgID, tid, lab string
			created         time.Time
		)
		if err := rows.Scan(&orgID, &tid, &lab, &created, &total); err != nil {
			return nil, 0, fmt.Errorf("scan label: %w", err)
		}
		items = append(items, ticket.Label{OrganizationID: orgID, TicketID: tid, Label: lab, CreatedAt: created})
	}
	return items, total, rows.Err()
}
