package postgres

import (
	"context"
	"encoding/json"

	"naokiagents/services/jobmachine"
)

var completeSQL = closeLeaseSQL(`status = 'FINISHED',
			    result = $5`)

// Complete moves the job held by lease to FINISHED with result and closes
// the lease's log with logStatus.
func (r *Queue) Complete(ctx context.Context, lease jobmachine.Lease, logStatus jobmachine.LogStatus, note string, result json.RawMessage) error {
	if len(result) == 0 {
		result = json.RawMessage("{}")
	}
	return r.closeLease(ctx, "complete", completeSQL, lease, logStatus, note, []byte(result))
}
