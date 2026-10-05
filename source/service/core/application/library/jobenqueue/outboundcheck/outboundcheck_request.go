package outboundcheck

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
	Scope outbound.Scope
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindOutboundCheck }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := fmt.Sprintf("outbound:%s:%s", r.Scope.Kind, r.Scope.Value)
	return r.JobConfiguration.IdempotencyKeyOrDefaults(defaultKey)
}

func (r JobRequest) LockKey() string {
	return r.IdempotencyKey()
}

// Keys lists the ticket the notification is about; other scopes name nothing
// the queue keys on.
func (r JobRequest) Keys() []string {
	if r.Scope.Kind != outbound.ScopeTicket {
		return nil
	}
	return jobenqueue.Keys([]string{r.Scope.Value}, "", "")
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{Scope: r.Scope})
}
