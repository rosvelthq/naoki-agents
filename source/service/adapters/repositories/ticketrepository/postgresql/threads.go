package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) CreateThread(ctx context.Context, t ticket.Thread) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO ticket_threads (ticket_id, type, created_at) VALUES ($1, $2, now()) RETURNING id`,
		t.TicketID, string(t.Type),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert thread: %w", err)
	}
	return id, nil
}

func (r *Repository) ListThreads(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, ticket_id, type, created_at, count(*) OVER() AS total
		 FROM ticket_threads
		 WHERE ticket_id = $1
		 ORDER BY created_at DESC, id
		 OFFSET $2 LIMIT NULLIF($3, 0)`,
		ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query threads: %w", err)
	}
	defer rows.Close()

	var items []ticket.Thread
	var total int
	for rows.Next() {
		var th ticket.Thread
		if err := rows.Scan(&th.ID, &th.TicketID, &th.Type, &th.CreatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan thread: %w", err)
		}
		items = append(items, th)
	}
	return items, total, rows.Err()
}
