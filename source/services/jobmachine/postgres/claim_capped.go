package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/services/jobmachine"
)

// claimCappedCandidates restricts the candidates to one kind ($2) while fewer
// than $3 rows of it are RUNNING overall and fewer than $4 in the
// candidate's organization. A row without organization counts against the
// rows without organization.
const claimCappedCandidates = `
			  AND q.kind = $2
			  AND (SELECT COUNT(*) FROM orc_jobs AS t
			       WHERE t.status = 'RUNNING' AND t.kind = q.kind) < $3
			  AND (SELECT COUNT(*) FROM orc_jobs AS o
			       WHERE o.status = 'RUNNING' AND o.kind = q.kind
			         AND o.organization_id IS NOT DISTINCT FROM q.organization_id) < $4`

// ClaimCapped claims one row of kind within caps. The counts are only as
// good as the snapshot they read, so capped claims of one kind are
// serialized: a transaction takes an advisory lock on the kind first, and
// the claim statement that follows reads a snapshot taken after any earlier
// capped claim committed. Read Committed gives each statement its own
// snapshot, which is why the lock is its own statement.
func (r *Queue) ClaimCapped(ctx context.Context, workerID string, kind jobmachine.Kind, caps jobmachine.Caps) (jobmachine.Job, jobmachine.JobLog, error) {
	if caps.Total <= 0 || caps.PerOrganization <= 0 {
		return jobmachine.Job{}, jobmachine.JobLog{}, fmt.Errorf("claim capped: caps must be positive (total=%d perOrganization=%d)", caps.Total, caps.PerOrganization)
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return jobmachine.Job{}, jobmachine.JobLog{}, fmt.Errorf("claim capped: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('orc_jobs.claim_capped:' || $1, 0))`, string(kind)); err != nil {
		return jobmachine.Job{}, jobmachine.JobLog{}, fmt.Errorf("claim capped: lock kind: %w", err)
	}
	got, logEntry, err := claim(ctx, tx, claimSQL(claimCappedCandidates, "$1"), workerID, string(kind), caps.Total, caps.PerOrganization)
	if err != nil {
		return jobmachine.Job{}, jobmachine.JobLog{}, err
	}
	if err := tx.Commit(); err != nil {
		return jobmachine.Job{}, jobmachine.JobLog{}, fmt.Errorf("claim capped: commit: %w", err)
	}
	return got, logEntry, nil
}
