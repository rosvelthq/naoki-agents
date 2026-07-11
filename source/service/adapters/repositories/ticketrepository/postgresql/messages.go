package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) CreateMessage(ctx context.Context, m ticket.Message) (string, time.Time, error) {
	var account any
	if m.AccountID != nil {
		account = *m.AccountID
	}
	var createdAtArg any
	if !m.CreatedAt.IsZero() {
		createdAtArg = m.CreatedAt.UTC()
	}
	var id string
	var createdAt time.Time
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tkt_messages (organization_id, ticket_thread_id, account_id, author, message, created_at)
		 VALUES ($1, $2, $3, $4, $5, COALESCE($6::timestamptz, now()))
		 RETURNING id, created_at`,
		r.org.ID(), m.ThreadID, account, string(m.Author), m.Message, createdAtArg,
	).Scan(&id, &createdAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("insert message: %w", err)
	}
	return id, createdAt, nil
}

func (r *Repository) ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, ticket_thread_id, account_id, author, message, created_at, count(*) OVER() AS total
		 FROM tkt_messages
		 WHERE organization_id = $1 AND ticket_thread_id = $2
		 ORDER BY created_at ASC, id
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), threadID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var items []ticket.Message
	var total int
	for rows.Next() {
		var (
			msg     ticket.Message
			account sql.NullString
			author  string
		)
		if err := rows.Scan(&msg.ID, &msg.OrganizationID, &msg.ThreadID, &account, &author, &msg.Message, &msg.CreatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan message: %w", err)
		}
		msg.Author = ticket.Author(author)
		if account.Valid {
			s := account.String
			msg.AccountID = &s
		}
		items = append(items, msg)
	}
	return items, total, rows.Err()
}
