package publish

import (
	"context"
	"database/sql"
	"errors"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
func (p *Postgres) PublishAtomic(ctx context.Context, org, thread string, ids []string) ([]conversations.Message, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, store.Wrap("begin publish", err)
	}
	defer tx.Rollback()
	next, err := store.LockAndNext(ctx, tx, org, thread)
	if err != nil {
		return nil, err
	}
	out := make([]conversations.Message, 0, len(ids))
	for i, id := range ids {
		m, err := store.ScanMessage(tx.QueryRowContext(ctx, `UPDATE thr_messages SET position=$4,published_at=now() WHERE organization_id=$1 AND thread_id=$2 AND id=$3 AND position IS NULL RETURNING `+store.MessageReturningColumns, org, thread, id, next+int64(i)))
		if errors.Is(err, conversations.ErrNotFound) {
			return nil, conversations.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := tx.Commit(); err != nil {
		return nil, store.Wrap("commit publish", err)
	}
	return out, nil
}
