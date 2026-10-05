package postgres

import (
	"context"
	"time"

	"naokiagents/services/jobmachine"
)

var failSQL = closeLeaseSQL(`status       = CASE WHEN attempt + 1 >= max_attempts THEN 'FINISHED' ELSE 'QUEUED' END,
			    claimable_at = CASE WHEN attempt + 1 >= max_attempts THEN claimable_at ELSE $5 END,
			    attempt      = attempt + 1`)

// Fail records a crash-class failure of the claim lease: the job goes back
// to QUEUED until claimableAt with one more attempt spent, or to FINISHED
// when that was its last attempt. The lease's log becomes FAILED.
func (r *Queue) Fail(ctx context.Context, lease jobmachine.Lease, crashErr string, claimableAt time.Time) error {
	return r.closeLease(ctx, "fail", failSQL, lease, jobmachine.LogStatusFailed, crashErr, claimableAt)
}
