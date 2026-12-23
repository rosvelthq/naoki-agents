package postgres

import (
	"context"
	"fmt"

	"naokiagents/services/jobmachine"
)

// closeLeaseSQL builds the one statement that closes a claim: jobUpdate
// moves the job row (its WHERE must hold it to $1 and the lease $2) and the
// lease's RUNNING log takes logStatus ($3) and the note ($4). Extra
// arguments start at $5. A row claimed before leases existed has a NULL
// lease_id and is matched by an empty lease; its log is then found by job.
//
// guards are extra conditions the job row must still meet.
func closeLeaseSQL(jobSet string, guards ...string) string {
	guard := ""
	for _, g := range guards {
		guard += "\n\t\t\t  AND " + g
	}
	return `
		WITH j AS (
			UPDATE orc_jobs
			SET ` + jobSet + `,
			    updated_at = now()
			WHERE id = $1
			  AND status = 'RUNNING'
			  AND lease_id IS NOT DISTINCT FROM $2::uuid` + guard + `
			RETURNING id
		), l AS (
			UPDATE orc_job_logs
			SET status      = $3,
			    note        = $4,
			    finished_at = now()
			WHERE job_id IN (SELECT id FROM j)
			  AND status = 'RUNNING'
			  AND ($2::uuid IS NULL OR id = $2::uuid)
			RETURNING id
		)
		SELECT COUNT(*) FROM j`
}

// closeLease runs a closeLeaseSQL statement and reports ErrLeaseLost when
// the lease no longer held the job, in which case nothing was written.
func (r *Queue) closeLease(ctx context.Context, op, query string, lease jobmachine.Lease, logStatus jobmachine.LogStatus, note string, extra ...any) error {
	args := append([]any{lease.JobID, leaseArg(lease), string(logStatus), note}, extra...)
	var closed int
	if err := r.conn(ctx).QueryRowContext(ctx, query, args...).Scan(&closed); err != nil {
		return fmt.Errorf("%s job: %w", op, err)
	}
	if closed == 0 {
		return fmt.Errorf("%s job %s: %w", op, lease.JobID, jobmachine.ErrLeaseLost)
	}
	return nil
}
