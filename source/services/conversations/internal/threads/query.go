package threads

import (
	"context"
	"database/sql"

	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Queries struct{ db *sql.DB }

func New(db *sql.DB) *Queries { return &Queries{db: db} }

func (q *Queries) Get(ctx context.Context, in conversations.GetThread) (conversations.Thread, error) {
	return store.ScanThread(q.db.QueryRowContext(ctx, `SELECT `+store.ThreadColumns+` FROM thr_threads t LEFT JOIN thr_ticket_threads tt ON tt.organization_id=t.organization_id AND tt.thread_id=t.id WHERE t.organization_id=$1 AND t.id=$2`, in.OrganizationID, in.ThreadID))
}

func (q *Queries) List(ctx context.Context, in conversations.ListThreads) ([]conversations.Thread, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+store.ThreadColumns+` FROM thr_threads t LEFT JOIN thr_ticket_threads tt ON tt.organization_id=t.organization_id AND tt.thread_id=t.id WHERE t.organization_id=$1 AND ($2='' OR t.type=$2) AND (NULLIF($3,'')::uuid IS NULL OR tt.ticket_id=NULLIF($3,'')::uuid) AND ($4::boolean = (t.archived_at IS NOT NULL)) AND (NULLIF($5,'')::uuid IS NULL OR EXISTS (SELECT 1 FROM thr_thread_members tm WHERE tm.organization_id=t.organization_id AND tm.thread_id=t.id AND tm.account_id=NULLIF($5,'')::uuid)) ORDER BY t.updated_at DESC, t.id DESC`, in.OrganizationID, string(in.Type), in.TicketID, in.Archived, in.AccountID)
	if err != nil {
		return nil, store.Wrap("list threads", err)
	}
	defer rows.Close()
	var out []conversations.Thread
	for rows.Next() {
		v, err := store.ScanThread(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, store.Wrap("list thread rows", err)
	}
	return out, nil
}

// Update sets only the fields given. An empty Title/Name clears it; archiving
// an archived thread keeps its original archived_at.
func (q *Queries) Update(ctx context.Context, in conversations.UpdateThread) (conversations.Thread, error) {
	var title, name, archived any
	if in.Title != nil {
		title = *in.Title
	}
	if in.Name != nil {
		name = *in.Name
	}
	if in.Archived != nil {
		archived = *in.Archived
	}
	r, err := q.db.ExecContext(ctx, `UPDATE thr_threads SET
		title = CASE WHEN $3::text IS NULL THEN title ELSE NULLIF($3::text,'') END,
		name = CASE WHEN $4::text IS NULL THEN name ELSE NULLIF($4::text,'') END,
		archived_at = CASE WHEN $5::boolean IS NULL THEN archived_at
		                   WHEN $5::boolean THEN coalesce(archived_at, now())
		                   ELSE NULL END,
		updated_at = now()
		WHERE organization_id=$1 AND id=$2`, in.OrganizationID, in.ThreadID, title, name, archived)
	if err != nil {
		return conversations.Thread{}, store.Wrap("update thread", err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return conversations.Thread{}, conversations.ErrNotFound
	}
	return q.Get(ctx, conversations.GetThread{OrganizationID: in.OrganizationID, ThreadID: in.ThreadID})
}
