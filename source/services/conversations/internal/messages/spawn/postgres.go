package spawn

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }

func (p *Postgres) AppendSpawned(ctx context.Context, c conversations.AppendSpawned) (conversations.Message, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return conversations.Message{}, store.Wrap("begin append spawned", err)
	}
	defer tx.Rollback()

	var typ conversations.ThreadType
	if err := tx.QueryRowContext(ctx,
		`SELECT type FROM thr_threads WHERE organization_id=$1 AND id=$2 FOR UPDATE`,
		c.OrganizationID, c.ThreadID,
	).Scan(&typ); err != nil {
		return conversations.Message{}, store.MapNoRows("lock spawned thread", err)
	}
	if typ != conversations.ThreadAssistant {
		return conversations.Message{}, fmt.Errorf("spawned event requires an assistant thread: %w", conversations.ErrInvalid)
	}

	row, err := Event(c)
	if err != nil {
		return conversations.Message{}, err
	}
	payload, err := json.Marshal(row.Payload)
	if err != nil {
		return conversations.Message{}, store.Wrap("encode spawned event", err)
	}
	if payload, err = store.CleanJSON(payload); err != nil {
		return conversations.Message{}, store.Wrap("clean spawned event", err)
	}
	next, err := store.LockAndNext(ctx, tx, c.OrganizationID, c.ThreadID)
	if err != nil {
		return conversations.Message{}, err
	}
	created, err := store.ScanMessage(tx.QueryRowContext(ctx,
		`INSERT INTO thr_messages (organization_id,id,thread_id,position,published_at,type,payload)
		 VALUES ($1,uuidv7(),$2,$3,now(),$4,$5)
		 RETURNING `+store.MessageReturningColumns,
		c.OrganizationID, c.ThreadID, next, row.Type, payload,
	))
	if err != nil {
		return conversations.Message{}, err
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE tkt_tickets
		 SET origin_thread_id=$3, origin_position=$4
		 WHERE organization_id=$1 AND id=$2
		   AND origin_thread_id IS NULL AND origin_position IS NULL`,
		c.OrganizationID, c.TicketID, c.ThreadID, next,
	)
	if err != nil {
		return conversations.Message{}, store.Wrap("record ticket origin", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return conversations.Message{}, store.Wrap("record ticket origin rows", err)
	}
	if affected != 1 {
		return conversations.Message{}, fmt.Errorf("record ticket origin: %w", conversations.ErrNotFound)
	}
	if err := tx.Commit(); err != nil {
		return conversations.Message{}, store.Wrap("commit append spawned", err)
	}
	return created, nil
}
