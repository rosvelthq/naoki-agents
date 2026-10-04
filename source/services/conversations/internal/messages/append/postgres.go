package append

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
func (p *Postgres) AppendAtomic(ctx context.Context, org, thread string, queue bool, rows []conversations.NewMessage) ([]conversations.Message, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, store.Wrap("begin append", err)
	}
	defer tx.Rollback()
	var next int64
	if !queue {
		next, err = store.LockAndNext(ctx, tx, org, thread)
		if err != nil {
			return nil, err
		}
	} else {
		var id string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM thr_threads WHERE organization_id=$1 AND id=$2`, org, thread).Scan(&id); err != nil {
			return nil, store.MapNoRows("find queued thread", err)
		}
	}
	out := make([]conversations.Message, 0, len(rows))
	for _, row := range rows {
		payload, err := json.Marshal(row.Payload)
		if err != nil {
			return nil, store.Wrap("encode appended payload", err)
		}
		if payload, err = store.CleanJSON(payload); err != nil {
			return nil, store.Wrap("clean appended payload", err)
		}
		var toolCallID *string
		if row.ToolCallID != nil {
			v := store.CleanText(*row.ToolCallID)
			toolCallID = &v
		}
		// A response with no turn opens its own: its turn is its own id, which
		// is therefore assigned here rather than by the column default.
		turnID := row.TurnID
		if row.Type == conversations.TypeAssistant && (turnID == nil || *turnID == "") {
			if row.ID == "" {
				if err := tx.QueryRowContext(ctx, `SELECT uuidv7()::text`).Scan(&row.ID); err != nil {
					return nil, store.Wrap("assign response id", err)
				}
			}
			own := row.ID
			turnID = &own
		}
		var id any
		if row.ID != "" {
			id = row.ID
		}
		var position any
		if !queue {
			position = next
		}
		m, err := store.ScanMessage(tx.QueryRowContext(ctx, `INSERT INTO thr_messages (organization_id,id,thread_id,position,published_at,type,account_id,agent_id,parent_message_id,turn_id,tool_call_id,payload) VALUES ($1,COALESCE($2::uuid,uuidv7()),$3,$4,CASE WHEN $4::bigint IS NULL THEN NULL ELSE now() END,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (organization_id,id) DO NOTHING RETURNING `+store.MessageReturningColumns, org, id, thread, position, row.Type, store.Nullable(row.AccountID), store.Nullable(row.AgentID), store.Nullable(row.ParentMessageID), store.Nullable(turnID), store.Nullable(toolCallID), payload))
		if errors.Is(err, conversations.ErrNotFound) {
			m, err = store.ScanMessage(tx.QueryRowContext(ctx, `SELECT `+store.MessageColumns+` FROM thr_messages m WHERE m.organization_id=$1 AND m.id=$2`, org, id))
			if err != nil {
				return nil, err
			}
			if m.ThreadID != thread {
				return nil, fmt.Errorf("append message belongs to another thread: %w", conversations.ErrInvalid)
			}
		} else if err != nil {
			return nil, err
		}
		out = append(out, m)
		if !queue && m.Position != nil && *m.Position == next {
			next++
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, store.Wrap("commit append", err)
	}
	return out, nil
}
