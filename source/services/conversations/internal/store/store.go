// Package store contains only row mapping and SQL shared across operations.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/services/conversations"
)

const MessageColumns = `
	m.organization_id, m.id, m.thread_id, m.position, m.published_at, m.type,
	m.account_id, m.agent_id, m.parent_message_id, m.turn_id, m.tool_call_id,
	m.payload, m.redacted_at, m.created_at`

const MessageReturningColumns = `
	organization_id, id, thread_id, position, published_at, type,
	account_id, agent_id, parent_message_id, turn_id, tool_call_id,
	payload, redacted_at, created_at`

const ThreadColumns = `
	t.organization_id, t.id, t.type, t.title, t.name, t.created_by,
	t.assigned_agent_id, tt.ticket_id, t.forked_from_thread_id,
	t.forked_at_position, t.created_at, t.updated_at, t.archived_at`

// LineageCTE resolves a thread and all fork ancestors with their position cap.
const LineageCTE = `WITH RECURSIVE lineage AS (
	SELECT t.organization_id,t.id,t.forked_from_thread_id,t.forked_at_position,9223372036854775807::bigint AS max_position FROM thr_threads t WHERE t.organization_id=$1 AND t.id=$2
	UNION ALL
	SELECT p.organization_id,p.id,p.forked_from_thread_id,p.forked_at_position,LEAST(l.max_position,l.forked_at_position) FROM thr_threads p JOIN lineage l ON p.organization_id=l.organization_id AND p.id=l.forked_from_thread_id
)
`

// HistoryCTE materializes a fork's logical history without copying rows.
const HistoryCTE = LineageCTE + `, history AS (
	SELECT m.organization_id,m.id,m.position FROM thr_messages m JOIN lineage l ON l.organization_id=m.organization_id AND l.id=m.thread_id WHERE m.position IS NOT NULL AND m.position<=l.max_position
)`

type Scanner interface{ Scan(...any) error }

func ScanThread(row Scanner) (conversations.Thread, error) {
	var t conversations.Thread
	var title, name, created, agent, ticket, parent sql.NullString
	var fork sql.NullInt64
	var archived sql.NullTime
	if err := row.Scan(&t.OrganizationID, &t.ID, &t.Type, &title, &name, &created, &agent, &ticket, &parent, &fork, &t.CreatedAt, &t.UpdatedAt, &archived); err != nil {
		return conversations.Thread{}, MapNoRows("scan thread", err)
	}
	t.Title = StringPtr(title)
	t.Name = StringPtr(name)
	t.CreatedBy = StringPtr(created)
	t.AssignedAgentID = StringPtr(agent)
	t.TicketID = StringPtr(ticket)
	t.ForkedFromThreadID = StringPtr(parent)
	if fork.Valid {
		v := fork.Int64
		t.ForkedAtPosition = &v
	}
	if archived.Valid {
		v := archived.Time
		t.ArchivedAt = &v
	}
	return t, nil
}

func ScanMessage(row Scanner) (conversations.Message, error) {
	var m conversations.Message
	var pos sql.NullInt64
	var account, agent, parent, turn, call sql.NullString
	var payload []byte
	var published, redacted sql.NullTime
	if err := row.Scan(&m.OrganizationID, &m.ID, &m.ThreadID, &pos, &published, &m.Type, &account, &agent, &parent, &turn, &call, &payload, &redacted, &m.CreatedAt); err != nil {
		return conversations.Message{}, MapNoRows("scan message", err)
	}
	if pos.Valid {
		v := pos.Int64
		m.Position = &v
	}
	if published.Valid {
		v := published.Time
		m.PublishedAt = &v
	}
	m.AccountID = StringPtr(account)
	m.AgentID = StringPtr(agent)
	m.ParentMessageID = StringPtr(parent)
	m.TurnID = StringPtr(turn)
	m.ToolCallID = StringPtr(call)
	if err := json.Unmarshal(payload, &m.Payload); err != nil {
		return conversations.Message{}, Wrap("decode message payload", err)
	}
	if redacted.Valid {
		v := redacted.Time
		m.RedactedAt = &v
	}
	return m, nil
}

func LockAndNext(ctx context.Context, tx *sql.Tx, org, thread string) (int64, error) {
	var fork sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT forked_at_position FROM thr_threads WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, thread).Scan(&fork); err != nil {
		return 0, MapNoRows("lock thread", err)
	}
	var max sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT max(position) FROM thr_messages WHERE organization_id=$1 AND thread_id=$2`, org, thread).Scan(&max); err != nil {
		return 0, Wrap("read next position", err)
	}
	if max.Valid {
		return max.Int64 + 1, nil
	}
	if fork.Valid {
		return fork.Int64 + 1, nil
	}
	return 1, nil
}

func Wrap(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("conversations: %s: %w", operation, err)
}
func MapNoRows(operation string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return conversations.ErrNotFound
	}
	return Wrap(operation, err)
}
func Nullable(p *string) any {
	if p == nil || *p == "" {
		return nil
	}
	return *p
}
func StringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	x := v.String
	return &x
}
