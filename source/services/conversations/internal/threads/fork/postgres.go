package fork

import (
	"context"
	"database/sql"
	"encoding/json"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }

// Fork creates the child and records the forked event on the parent in one
// transaction: a fork never exists without its trace on the parent.
func (p *Postgres) Fork(ctx context.Context, c conversations.ForkThread) (conversations.Thread, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return conversations.Thread{}, store.Wrap("begin fork thread", err)
	}
	defer tx.Rollback()
	var typ conversations.ThreadType
	var ticket sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT t.type,tt.ticket_id FROM thr_threads t LEFT JOIN thr_ticket_threads tt ON tt.organization_id=t.organization_id AND tt.thread_id=t.id WHERE t.organization_id=$1 AND t.id=$2 FOR UPDATE OF t`, c.OrganizationID, c.ThreadID).Scan(&typ, &ticket); err != nil {
		return conversations.Thread{}, store.MapNoRows("lock fork parent", err)
	}
	if c.TargetTicketID != nil {
		ticket = sql.NullString{String: *c.TargetTicketID, Valid: true}
	}
	// 0 keeps none of the parent's rows, so there is no position to check.
	if c.AtPosition > 0 {
		var exists bool
		if err := tx.QueryRowContext(ctx, store.HistoryCTE+` SELECT EXISTS(SELECT 1 FROM history WHERE position=$3)`, c.OrganizationID, c.ThreadID, c.AtPosition).Scan(&exists); err != nil {
			return conversations.Thread{}, store.Wrap("validate fork position", err)
		}
		if !exists {
			return conversations.Thread{}, conversations.ErrNotFound
		}
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO thr_threads (organization_id,type,created_by,forked_from_thread_id,forked_at_position) VALUES ($1,$2,$3,$4,$5) RETURNING id`, c.OrganizationID, typ, store.Nullable(c.CreatedBy), c.ThreadID, c.AtPosition).Scan(&id); err != nil {
		return conversations.Thread{}, store.Wrap("insert fork", err)
	}
	if ticket.Valid {
		if _, err := tx.ExecContext(ctx, `INSERT INTO thr_ticket_threads (organization_id,ticket_id,thread_id) VALUES ($1,$2,$3)`, c.OrganizationID, ticket.String, id); err != nil {
			return conversations.Thread{}, store.Wrap("attach fork ticket", err)
		}
	}
	if err := recordForked(ctx, tx, c, id); err != nil {
		return conversations.Thread{}, err
	}
	out, err := store.ScanThread(tx.QueryRowContext(ctx, `SELECT `+store.ThreadColumns+` FROM thr_threads t LEFT JOIN thr_ticket_threads tt ON tt.organization_id=t.organization_id AND tt.thread_id=t.id WHERE t.organization_id=$1 AND t.id=$2`, c.OrganizationID, id))
	if err != nil {
		return conversations.Thread{}, err
	}
	if err := tx.Commit(); err != nil {
		return conversations.Thread{}, store.Wrap("commit fork", err)
	}
	return out, nil
}

// recordForked publishes the forked event at the parent's next position.
func recordForked(ctx context.Context, tx *sql.Tx, c conversations.ForkThread, childID string) error {
	row, err := ForkedEvent(childID, c.AtPosition)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(row.Payload)
	if err != nil {
		return store.Wrap("encode forked event", err)
	}
	if payload, err = store.CleanJSON(payload); err != nil {
		return store.Wrap("clean forked event", err)
	}
	next, err := store.LockAndNext(ctx, tx, c.OrganizationID, c.ThreadID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO thr_messages (organization_id,id,thread_id,position,published_at,type,payload) VALUES ($1,uuidv7(),$2,$3,now(),$4,$5)`, c.OrganizationID, c.ThreadID, next, row.Type, payload); err != nil {
		return store.Wrap("record forked event", err)
	}
	return nil
}
