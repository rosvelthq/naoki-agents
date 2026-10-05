package decomposition

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
	TicketID      string
	EvaluationRef string
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindDecomposition }

func (r JobRequest) IdempotencyKey() string {
	return r.JobConfiguration.IdempotencyKeyOrDefaults(fmt.Sprintf("ticket:%s:%s", r.TicketID, strings.ToLower(string(job.KindDecomposition))))
}

// Keys lists the ticket this job concerns.
func (r JobRequest) Keys() []string {
	return jobenqueue.Keys([]string{r.TicketID}, "", "")
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{TicketID: r.TicketID, EvaluationRef: r.EvaluationRef})
}
