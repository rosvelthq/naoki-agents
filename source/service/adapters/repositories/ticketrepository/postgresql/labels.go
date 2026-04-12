package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) AddLabel(ctx context.Context, ticketID, label string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO ticket_labels (ticket_id, label, created_at) VALUES ($1, $2, now())`,
		ticketID, label,
	)
	if err != nil {
		return fmt.Errorf("add label: %w", err)
	}
	return nil
}

func (r *Repository) RemoveLabel(ctx context.Context, ticketID, label string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM ticket_labels WHERE ticket_id = $1 AND label = $2`,
		ticketID, label,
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
		`SELECT ticket_id, label, created_at, count(*) OVER() AS total
		 FROM ticket_labels
		 WHERE ticket_id = $1
		 ORDER BY label
		 OFFSET $2 LIMIT NULLIF($3, 0)`,
		ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query labels: %w", err)
	}
	defer rows.Close()

	var items []ticket.Label
	var total int
	for rows.Next() {
		var (
			tid, lab string
			created  time.Time
		)
		if err := rows.Scan(&tid, &lab, &created, &total); err != nil {
			return nil, 0, fmt.Errorf("scan label: %w", err)
		}
		items = append(items, ticket.Label{TicketID: tid, Label: lab, CreatedAt: created})
	}
	return items, total, rows.Err()
}
