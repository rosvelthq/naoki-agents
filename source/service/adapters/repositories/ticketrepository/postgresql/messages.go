package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) CreateMessage(ctx context.Context, m ticket.Message) (string, time.Time, error) {
	var account any
	if m.AccountID != nil {
		account = *m.AccountID
	}
	var parent any
	if m.ParentMessageID != nil {
		parent = *m.ParentMessageID
	}
	var agent any
	if m.AgentID != nil {
		agent = *m.AgentID
	}
	var createdAtArg any
	if !m.CreatedAt.IsZero() {
		createdAtArg = m.CreatedAt.UTC()
	}
	var id string
	var createdAt time.Time
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tkt_messages (
			organization_id, ticket_thread_id, parent_message_id, account_id, agent_id, author, message, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE($8::timestamptz, now()))
		 RETURNING id, created_at`,
		r.org.ID(), m.ThreadID, parent, account, agent, string(m.Author), m.Message, createdAtArg,
	).Scan(&id, &createdAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("insert message: %w", err)
	}
	return id, createdAt, nil
}

func (r *Repository) GetMessageByID(ctx context.Context, id string) (*ticket.Message, error) {
	var (
		msg     ticket.Message
		parent  sql.NullString
		account sql.NullString
		agent   sql.NullString
		author  string
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, ticket_thread_id, parent_message_id, account_id, agent_id, author, message, created_at
		 FROM tkt_messages
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	).Scan(
		&msg.ID, &msg.OrganizationID, &msg.ThreadID, &parent, &account, &agent,
		&author, &msg.Message, &msg.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}
	msg.Author = ticket.Author(author)
	scanMessageOptionals(&msg, parent, account, agent)
	return &msg, nil
}

func (r *Repository) ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, ticket_thread_id, parent_message_id, account_id, agent_id, author, message, created_at,
		        count(*) OVER() AS total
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
			parent  sql.NullString
			account sql.NullString
			agent   sql.NullString
			author  string
		)
		if err := rows.Scan(
			&msg.ID, &msg.OrganizationID, &msg.ThreadID, &parent, &account, &agent,
			&author, &msg.Message, &msg.CreatedAt, &total,
		); err != nil {
			return nil, 0, fmt.Errorf("scan message: %w", err)
		}
		msg.Author = ticket.Author(author)
		scanMessageOptionals(&msg, parent, account, agent)
		items = append(items, msg)
	}
	return items, total, rows.Err()
}

func scanMessageOptionals(msg *ticket.Message, parent, account, agent sql.NullString) {
	if parent.Valid {
		s := parent.String
		msg.ParentMessageID = &s
	}
	if account.Valid {
		s := account.String
		msg.AccountID = &s
	}
	if agent.Valid {
		s := agent.String
		msg.AgentID = &s
	}
}
