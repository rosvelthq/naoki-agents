package billingseatsync

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
}

var (
	_ interfaces.JobEnqueueRequest      = JobRequest{}
	_ interfaces.JobEnqueueLockKey      = JobRequest{}
	_ interfaces.JobEnqueueOrganization = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindBillingSeatSync }

func (r JobRequest) IdempotencyKey() string {
	return r.JobConfiguration.IdempotencyKeyOrDefaults("billing:seatsync")
}

func (r JobRequest) LockKey() string {
	return r.IdempotencyKey()
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	orgID := r.OrganizationID()
	if orgID == "" {
		return nil, fmt.Errorf("billingseatsync enqueue: organization id is required")
	}
	return json.Marshal(job.BillingSeatSyncPayload{OrganizationID: orgID})
}
