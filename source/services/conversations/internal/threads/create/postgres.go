package create

import (
	"context"
	"database/sql"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
func (p *Postgres) Create(ctx context.Context, cmd conversations.CreateThread) (conversations.Thread, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return conversations.Thread{}, store.Wrap("begin create thread", err)
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO thr_threads (organization_id,type,title,name,created_by,assigned_agent_id) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, cmd.OrganizationID, cmd.Type, store.Nullable(cmd.Title), store.Nullable(cmd.Name), store.Nullable(cmd.CreatedBy), store.Nullable(cmd.AssignedAgentID)).Scan(&id); err != nil {
		return conversations.Thread{}, store.Wrap("insert thread", err)
	}
	for i, account := range cmd.Members {
		role := "participant"
		if i == 0 {
			role = "owner"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO thr_thread_members (organization_id,thread_id,account_id,role) VALUES ($1,$2,$3,$4)`, cmd.OrganizationID, id, account, role); err != nil {
			return conversations.Thread{}, store.Wrap("insert thread member", err)
		}
	}
	if cmd.TicketID != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO thr_ticket_threads (organization_id,ticket_id,thread_id) VALUES ($1,$2,$3)`, cmd.OrganizationID, *cmd.TicketID, id); err != nil {
			return conversations.Thread{}, store.Wrap("attach thread ticket", err)
		}
	}
	out, err := store.ScanThread(tx.QueryRowContext(ctx, `SELECT `+store.ThreadColumns+` FROM thr_threads t LEFT JOIN thr_ticket_threads tt ON tt.organization_id=t.organization_id AND tt.thread_id=t.id WHERE t.organization_id=$1 AND t.id=$2`, cmd.OrganizationID, id))
	if err != nil {
		return conversations.Thread{}, err
	}
	if err := tx.Commit(); err != nil {
		return conversations.Thread{}, store.Wrap("commit create thread", err)
	}
	return out, nil
}
