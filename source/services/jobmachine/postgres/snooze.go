package postgres

import (
	"context"
	"time"

	"naokiagents/services/jobmachine"
)

var snoozeSQL = closeLeaseSQL(`status       = 'QUEUED',
			    claimable_at = $5`)

// Snooze parks the job held by lease until claimableAt without spending an
// attempt. The lease's log becomes SNOOZED.
func (r *Queue) Snooze(ctx context.Context, lease jobmachine.Lease, reason string, claimableAt time.Time) error {
	return r.closeLease(ctx, "snooze", snoozeSQL, lease, jobmachine.LogStatusSnoozed, reason, claimableAt)
}
