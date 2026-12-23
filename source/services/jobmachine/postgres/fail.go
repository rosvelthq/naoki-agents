package postgres

import (
	"context"
	"time"

	"naokiagents/services/jobmachine"
)

const failSet = `status       = CASE WHEN attempt + 1 >= max_attempts THEN 'FINISHED' ELSE 'QUEUED' END,
			    claimable_at = CASE WHEN attempt + 1 >= max_attempts THEN claimable_at ELSE $5 END,
			    attempt      = attempt + 1`

var failSQL = closeLeaseSQL(failSet)

// failStaleSQL is failSQL for a job that still shows no activity since $6.
var failStaleSQL = closeLeaseSQL(failSet, "last_activity_at < $6")

// Fail records a crash-class failure of the claim lease: the job goes back
// to QUEUED until claimableAt with one more attempt spent, or to FINISHED
// when that was its last attempt. The lease's log becomes FAILED.
func (r *Queue) Fail(ctx context.Context, lease jobmachine.Lease, crashErr string, claimableAt time.Time) error {
	return r.closeLease(ctx, "fail", failSQL, lease, jobmachine.LogStatusFailed, crashErr, claimableAt)
}
