package fork

import (
	"context"
	"database/sql"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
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
	var exists bool
	if err := tx.QueryRowContext(ctx, store.HistoryCTE+` SELECT EXISTS(SELECT 1 FROM history WHERE position=$3)`, c.OrganizationID, c.ThreadID, c.AtPosition).Scan(&exists); err != nil {
		return conversations.Thread{}, store.Wrap("validate fork position", err)
	}
	if !exists {
		return conversations.Thread{}, conversations.ErrNotFound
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
	out, err := store.ScanThread(tx.QueryRowContext(ctx, `SELECT `+store.ThreadColumns+` FROM thr_threads t LEFT JOIN thr_ticket_threads tt ON tt.organization_id=t.organization_id AND tt.thread_id=t.id WHERE t.organization_id=$1 AND t.id=$2`, c.OrganizationID, id))
	if err != nil {
		return conversations.Thread{}, err
	}
	if err := tx.Commit(); err != nil {
		return conversations.Thread{}, store.Wrap("commit fork", err)
	}
	return out, nil
}
