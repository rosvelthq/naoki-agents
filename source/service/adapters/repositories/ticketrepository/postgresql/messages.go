package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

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
	significance := m.Significance
	if significance == "" {
		significance = ticket.SignificanceTurn
	}
	kind := m.Kind
	if kind == "" {
		kind = ticket.MessageKindProse
	}
	var llm any
	if m.LLMContent != nil {
		llm = utf8Text(*m.LLMContent)
	}
	var toolCallID any
	if m.ToolCallID != nil {
		toolCallID = utf8Text(*m.ToolCallID)
	}
	var toolName any
	if m.ToolName != nil {
		toolName = utf8Text(*m.ToolName)
	}
	var publishedAtArg any
	switch {
	case m.DeferPublish:
		publishedAtArg = nil
	case m.PublishedAt != nil && !m.PublishedAt.IsZero():
		publishedAtArg = m.PublishedAt.UTC()
	case !m.CreatedAt.IsZero():
		publishedAtArg = m.CreatedAt.UTC()
	default:
		publishedAtArg = nil // COALESCE with created_at/now in SQL
	}

	args := []any{
		r.org.ID(), m.ThreadID, parent, account, agent, string(m.Author), utf8Text(m.Message),
		string(kind), llm, toolCallID, toolName, string(significance), createdAtArg,
		m.DeferPublish, publishedAtArg,
	}

	// Prefer ambient tx from ctx (TxManager / WithTx). Otherwise open a local
	// tx only when tool_calls need atomicity with the parent row.
	if ambient, ok := r.pg.Conn(ctx).(*sql.Tx); ok {
		return r.insertMessageWithCalls(ctx, ambient, m.ToolCalls, args)
	}
	if len(m.ToolCalls) == 0 {
		var id string
		var createdAt time.Time
		err := r.pg.Conn(ctx).QueryRowContext(ctx,
			insertMessageSQL, args...,
		).Scan(&id, &createdAt)
		if err != nil {
			return "", time.Time{}, fmt.Errorf("insert message: %w", err)
		}
		return id, createdAt, nil
	}

	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("begin message tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	id, createdAt, err := r.insertMessageWithCalls(ctx, tx, m.ToolCalls, args)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", time.Time{}, fmt.Errorf("commit message: %w", err)
	}
	return id, createdAt, nil
}

func (r *Repository) UpdateMessageContent(ctx context.Context, messageID, content string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_messages
		SET message = $3
		WHERE organization_id = $1
		  AND id = $2
	`, r.org.ID(), messageID, utf8Text(content))
	if err != nil {
		return fmt.Errorf("update message content: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("update message content: not found")
	}
	return nil
}

func (r *Repository) UpdateUserMessageContent(ctx context.Context, messageID, content string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_messages
		SET message = $3
		WHERE organization_id = $1
		  AND id = $2
		  AND author = $4
	`, r.org.ID(), messageID, utf8Text(content), string(ticket.AuthorUser))
	if err != nil {
		return fmt.Errorf("update user message content: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("update user message content: not found or not user author")
	}
	return nil
}

func (r *Repository) DeleteUserMessage(ctx context.Context, messageID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		DELETE FROM thr_messages
		WHERE organization_id = $1
		  AND id = $2
		  AND author = $3
	`, r.org.ID(), messageID, string(ticket.AuthorUser))
	if err != nil {
		return fmt.Errorf("delete user message: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("delete user message: not found or not user author")
	}
	return nil
}

func (r *Repository) PublishMessages(ctx context.Context, messageIDs []string, at time.Time) error {
	if len(messageIDs) == 0 {
		return nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if _, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_messages
		SET published_at = $3
		WHERE organization_id = $1
		  AND id = ANY($2::uuid[])
	`, r.org.ID(), pq.Array(messageIDs), at.UTC()); err != nil {
		return fmt.Errorf("publish messages: %w", err)
	}
	return nil
}

const insertMessageSQL = `INSERT INTO thr_messages (
	organization_id, thread_id, parent_message_id, account_id, agent_id,
	author, message, kind, llm_content, tool_call_id, tool_name, significance, created_at, published_at
) VALUES (
	$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
	COALESCE($13::timestamptz, now()),
	CASE
		WHEN $14::boolean THEN NULL
		ELSE COALESCE($15::timestamptz, COALESCE($13::timestamptz, now()))
	END
)
 RETURNING id, created_at`

func (r *Repository) insertMessageWithCalls(
	ctx context.Context,
	tx *sql.Tx,
	calls []ticket.MessageToolCall,
	args []any,
) (string, time.Time, error) {
	var id string
	var createdAt time.Time
	if err := tx.QueryRowContext(ctx, insertMessageSQL, args...).Scan(&id, &createdAt); err != nil {
		return "", time.Time{}, fmt.Errorf("insert message: %w", err)
	}
	for _, tc := range calls {
		preview := tc.HumanPreview
		if preview == "" {
			preview = tc.Name
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO thr_message_tool_calls (
				organization_id, message_id, tool_call_id, name, arguments, human_preview, position, thought_signature
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			r.org.ID(), id,
			utf8Text(tc.ToolCallID), utf8Text(tc.Name), utf8Text(tc.Arguments),
			utf8Text(preview), tc.Position, utf8Text(tc.ThoughtSignature),
		); err != nil {
			return "", time.Time{}, fmt.Errorf("insert message tool call: %w", err)
		}
	}
	return id, createdAt, nil
}

func (r *Repository) GetMessageByID(ctx context.Context, id string) (*ticket.Message, error) {
	var (
		msg          ticket.Message
		parent       sql.NullString
		account      sql.NullString
		agent        sql.NullString
		author       string
		kind         string
		llm          sql.NullString
		toolCallID   sql.NullString
		toolName     sql.NullString
		significance string
		published    sql.NullTime
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, thread_id, parent_message_id, account_id, agent_id,
		        author, message, kind, llm_content, tool_call_id, tool_name, significance, created_at, published_at
		 FROM thr_messages
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	).Scan(
		&msg.ID, &msg.OrganizationID, &msg.ThreadID, &parent, &account, &agent,
		&author, &msg.Message, &kind, &llm, &toolCallID, &toolName, &significance, &msg.CreatedAt, &published,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}
	msg.Author = ticket.Author(author)
	msg.Kind = ticket.MessageKind(kind)
	msg.Significance = ticket.Significance(significance)
	if published.Valid {
		t := published.Time.UTC()
		msg.PublishedAt = &t
	}
	scanMessageOptionals(&msg, parent, account, agent, llm, toolCallID, toolName)
	calls, err := r.listToolCalls(ctx, []string{msg.ID})
	if err != nil {
		return nil, err
	}
	msg.ToolCalls = calls[msg.ID]
	return &msg, nil
}

func (r *Repository) ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, thread_id, parent_message_id, account_id, agent_id,
		        author, message, kind, llm_content, tool_call_id, tool_name, significance, created_at, published_at,
		        count(*) OVER() AS total
		 FROM thr_messages
		 WHERE organization_id = $1 AND thread_id = $2
		 ORDER BY published_at ASC NULLS LAST, id ASC
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), threadID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var items []ticket.Message
	var ids []string
	var total int
	for rows.Next() {
		var (
			msg          ticket.Message
			parent       sql.NullString
			account      sql.NullString
			agent        sql.NullString
			author       string
			kind         string
			llm          sql.NullString
			toolCallID   sql.NullString
			toolName     sql.NullString
			significance string
			published    sql.NullTime
		)
		if err := rows.Scan(
			&msg.ID, &msg.OrganizationID, &msg.ThreadID, &parent, &account, &agent,
			&author, &msg.Message, &kind, &llm, &toolCallID, &toolName, &significance, &msg.CreatedAt, &published, &total,
		); err != nil {
			return nil, 0, fmt.Errorf("scan message: %w", err)
		}
		msg.Author = ticket.Author(author)
		msg.Kind = ticket.MessageKind(kind)
		msg.Significance = ticket.Significance(significance)
		if published.Valid {
			t := published.Time.UTC()
			msg.PublishedAt = &t
		}
		scanMessageOptionals(&msg, parent, account, agent, llm, toolCallID, toolName)
		items = append(items, msg)
		ids = append(ids, msg.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	calls, err := r.listToolCalls(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		items[i].ToolCalls = calls[items[i].ID]
	}
	return items, total, nil
}

func (r *Repository) listToolCalls(ctx context.Context, messageIDs []string) (map[string][]ticket.MessageToolCall, error) {
	out := make(map[string][]ticket.MessageToolCall)
	if len(messageIDs) == 0 {
		return out, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT message_id, tool_call_id, name, arguments, human_preview, position, thought_signature
		 FROM thr_message_tool_calls
		 WHERE organization_id = $1 AND message_id = ANY($2)
		 ORDER BY message_id, position, tool_call_id`,
		r.org.ID(), pq.Array(messageIDs),
	)
	if err != nil {
		return nil, fmt.Errorf("query message tool calls: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			messageID string
			tc        ticket.MessageToolCall
		)
		if err := rows.Scan(&messageID, &tc.ToolCallID, &tc.Name, &tc.Arguments, &tc.HumanPreview, &tc.Position, &tc.ThoughtSignature); err != nil {
			return nil, fmt.Errorf("scan message tool call: %w", err)
		}
		out[messageID] = append(out[messageID], tc)
	}
	return out, rows.Err()
}

func scanMessageOptionals(
	msg *ticket.Message,
	parent, account, agent, llm, toolCallID, toolName sql.NullString,
) {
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
	if llm.Valid {
		s := llm.String
		msg.LLMContent = &s
	}
	if toolCallID.Valid {
		s := toolCallID.String
		msg.ToolCallID = &s
	}
	if toolName.Valid {
		s := toolName.String
		msg.ToolName = &s
	}
}
