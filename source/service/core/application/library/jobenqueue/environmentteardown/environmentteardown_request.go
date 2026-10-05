package environmentteardown

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobPayload struct {
	TicketID      string `json:"ticket_id"`
	EnvironmentID string `json:"environment_id,omitempty"`
	Reboot        bool   `json:"reboot,omitempty"`
	CreatedBy     string `json:"created_by,omitempty"`
}

type JobRequest struct {
	jobenqueue.JobConfiguration
	TicketID      string
	EnvironmentID string
	Reboot        bool
	CreatedBy     string
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindEnvironmentTeardown }

// IdempotencyKey collapses repeated requests for the same target *and intent*.
// Environment-scoped teardowns key on the environment so a user clicking destroy twice
// does not queue two jobs; ticket-scoped teardowns keep the historical ticket key.
//
// The intent has to be in the key. Destroy and hard reboot are both
// KindEnvironmentTeardown on the same environment, but a reboot reprovisions afterwards
// and a destroy does not — on a shared key the queue returns the job already QUEUED or
// RUNNING and the second request silently executes the first one's payload. Destroy
// after reboot leaves the preview alive; reboot after destroy leaves it dead with the UI
// stuck on REBOOTING.
func (r JobRequest) IdempotencyKey() string {
	return r.JobConfiguration.IdempotencyKeyOrDefaults(
		fmt.Sprintf("%s:%s", r.targetKey(), r.intent()),
	)
}

// LockKey deliberately drops the intent. Separate idempotency keys let a destroy and a
// reboot sit in the queue at the same time, but running them concurrently would have the
// reboot's provision race the destroy's teardown on one environment. A shared lock
// serialises them, and the request made later is claimed later, so it wins.
func (r JobRequest) LockKey() string { return r.targetKey() }

func (r JobRequest) targetKey() string {
	if r.EnvironmentID != "" {
		return fmt.Sprintf("environment-teardown:%s", r.EnvironmentID)
	}
	return fmt.Sprintf("environment-teardown:%s", r.TicketID)
}

func (r JobRequest) intent() string {
	if r.Reboot {
		return "reboot"
	}
	return "teardown"
}

// MaxAttempts allows retries for plain teardown, which is idempotent. A reboot also
// provisions, and a retry after a successful provision would collide with the
// one-active-environment-per-ticket rule, so it runs once.
// Keys lists the ticket this job concerns.
func (r JobRequest) Keys() []string {
	return jobenqueue.Keys([]string{r.TicketID}, "", "")
}

func (r JobRequest) MaxAttempts() int {
	if r.Reboot {
		return r.JobConfiguration.MaxAttemptsOrDefaults(1)
	}
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{
		TicketID:      r.TicketID,
		EnvironmentID: r.EnvironmentID,
		Reboot:        r.Reboot,
		CreatedBy:     r.CreatedBy,
	})
}
