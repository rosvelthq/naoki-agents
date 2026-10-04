package lease

import (
	"context"
	"database/sql"
	"errors"
	"github.com/lib/pq"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
	"time"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
func (p *Postgres) Acquire(ctx context.Context, c conversations.AcquireLease) (conversations.Lease, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return conversations.Lease{}, store.Wrap("begin acquire lease", err)
	}
	defer tx.Rollback()
	prefix := "current_send"
	if c.Kind == conversations.LeaseAgentic {
		prefix = "agentic_send"
	}
	// The lease age is computed by the database clock that wrote started_at,
	// never by this process's clock: with several replicas a skewed host would
	// otherwise expire a live lease early or hold a dead one too long.
	var busy bool
	// Busy means held by ANOTHER lease and not yet expired. Re-acquiring with
	// the holder's own LeaseID refreshes it: that is the heartbeat (Touch) of
	// long agentic turns, without a separate method.
	if err := tx.QueryRowContext(ctx, `SELECT `+prefix+`_id IS NOT NULL AND `+prefix+`_id <> $4::uuid
		AND `+prefix+`_started_at IS NOT NULL
		AND now() - `+prefix+`_started_at <= make_interval(secs => $3)
		FROM thr_threads WHERE organization_id=$1 AND id=$2 FOR UPDATE`, c.OrganizationID, c.ThreadID, c.Timeout.Seconds(), c.LeaseID).Scan(&busy); err != nil {
		return conversations.Lease{}, store.MapNoRows("lock lease thread", err)
	}
	if busy {
		return conversations.Lease{}, conversations.ErrLeaseBusy
	}
	var at time.Time
	if c.Kind == conversations.LeaseSend {
		err = tx.QueryRowContext(ctx, `UPDATE thr_threads SET current_send_id=$3,current_send_account_id=$4,current_send_started_at=now() WHERE organization_id=$1 AND id=$2 RETURNING current_send_started_at`, c.OrganizationID, c.ThreadID, c.LeaseID, c.AccountID).Scan(&at)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE thr_threads SET agentic_send_id=$3,agentic_send_account_id=$4,agentic_send_started_at=now() WHERE organization_id=$1 AND id=$2 RETURNING agentic_send_started_at`, c.OrganizationID, c.ThreadID, c.LeaseID, c.AccountID).Scan(&at)
	}
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return conversations.Lease{}, conversations.ErrLeaseBusy
		}
		return conversations.Lease{}, store.Wrap("set lease", err)
	}
	if err := tx.Commit(); err != nil {
		return conversations.Lease{}, store.Wrap("commit acquire lease", err)
	}
	return conversations.Lease{ID: c.LeaseID, Kind: c.Kind, AccountID: c.AccountID, StartedAt: at}, nil
}
func (p *Postgres) Touch(ctx context.Context, c conversations.TouchLease) error {
	query := `UPDATE thr_threads SET current_send_started_at=now() WHERE organization_id=$1 AND id=$2 AND current_send_id=$3`
	if c.Kind == conversations.LeaseAgentic {
		query = `UPDATE thr_threads SET agentic_send_started_at=now() WHERE organization_id=$1 AND id=$2 AND agentic_send_id=$3`
	}
	r, err := p.db.ExecContext(ctx, query, c.OrganizationID, c.ThreadID, c.LeaseID)
	if err != nil {
		return store.Wrap("touch lease", err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return conversations.ErrLeaseLost
	}
	return nil
}

func (p *Postgres) Release(ctx context.Context, c conversations.ReleaseLease) error {
	query := `UPDATE thr_threads SET current_send_id=NULL,current_send_account_id=NULL,current_send_started_at=NULL WHERE organization_id=$1 AND id=$2 AND current_send_id=$3`
	if c.Kind == conversations.LeaseAgentic {
		query = `UPDATE thr_threads SET agentic_send_id=NULL,agentic_send_account_id=NULL,agentic_send_started_at=NULL WHERE organization_id=$1 AND id=$2 AND agentic_send_id=$3`
	}
	r, err := p.db.ExecContext(ctx, query, c.OrganizationID, c.ThreadID, c.LeaseID)
	if err != nil {
		return store.Wrap("release lease", err)
	}
	n, _ := r.RowsAffected()
	if n == 0 {
		return conversations.ErrLeaseLost
	}
	return nil
}
