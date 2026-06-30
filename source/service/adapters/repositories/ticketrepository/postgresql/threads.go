package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) CreateThread(ctx context.Context, t ticket.Thread) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tkt_threads (organization_id, ticket_id, type, created_at)
		 VALUES ($1, $2, $3, now())
		 RETURNING id`,
		r.org.ID(), t.TicketID, string(t.Type),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert thread: %w", err)
	}
	return id, nil
}

func (r *Repository) GetThreadByID(ctx context.Context, id string) (*ticket.Thread, error) {
	var th ticket.Thread
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, ticket_id, type, created_at FROM tkt_threads WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	).Scan(&th.ID, &th.OrganizationID, &th.TicketID, &th.Type, &th.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get thread: %w", err)
	}
	return &th, nil
}

func (r *Repository) ListThreads(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, ticket_id, type, created_at, count(*) OVER() AS total
		 FROM tkt_threads
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY created_at DESC, id
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query threads: %w", err)
	}
	defer rows.Close()

	var items []ticket.Thread
	var total int
	for rows.Next() {
		var th ticket.Thread
		if err := rows.Scan(&th.ID, &th.OrganizationID, &th.TicketID, &th.Type, &th.CreatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan thread: %w", err)
		}
		items = append(items, th)
	}
	return items, total, rows.Err()
}
