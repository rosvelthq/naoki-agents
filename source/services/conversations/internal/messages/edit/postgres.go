package edit

import (
	"context"
	"database/sql"
	"errors"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
func (p *Postgres) Edit(ctx context.Context, c conversations.EditUserMessage) (conversations.Message, bool, error) {
	m, err := store.ScanMessage(p.db.QueryRowContext(ctx, `UPDATE thr_messages SET payload=jsonb_set(payload,'{view,text}',to_jsonb($5::text),true) WHERE organization_id=$1 AND (NULLIF($2,'')::uuid IS NULL OR thread_id=NULLIF($2,'')::uuid) AND id=$3 AND type='user' AND account_id=$4 RETURNING `+store.MessageReturningColumns, c.OrganizationID, c.ThreadID, c.MessageID, c.AccountID, c.Text))
	if errors.Is(err, conversations.ErrNotFound) {
		return conversations.Message{}, false, nil
	}
	return m, err == nil, err
}
func (p *Postgres) Delete(ctx context.Context, c conversations.DeleteUserMessage) (bool, error) {
	r, err := p.db.ExecContext(ctx, `DELETE FROM thr_messages WHERE organization_id=$1 AND (NULLIF($2,'')::uuid IS NULL OR thread_id=NULLIF($2,'')::uuid) AND id=$3 AND type='user' AND account_id=$4`, c.OrganizationID, c.ThreadID, c.MessageID, c.AccountID)
	if err != nil {
		return false, store.Wrap("delete user message", err)
	}
	n, _ := r.RowsAffected()
	return n > 0, nil
}
