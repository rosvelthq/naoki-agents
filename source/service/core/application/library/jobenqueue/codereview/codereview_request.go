package codereview

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
	InstallationID string
	RepoFullName   string
	PRNumber       int
	TicketID       string
	AttemptID      string
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindCodeReview }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := ""
	if r.AttemptID != "" && r.PRNumber > 0 {
		defaultKey = fmt.Sprintf("attempt:%s:code_review:pr:%d", r.AttemptID, r.PRNumber)
	}
	return r.JobConfiguration.IdempotencyKeyOrDefaults(defaultKey)
}

// Keys lists the ticket this job concerns.
func (r JobRequest) Keys() []string {
	return jobenqueue.Keys([]string{r.TicketID}, "", "")
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	if r.AttemptID == "" {
		return nil, fmt.Errorf("codereview enqueue: AttemptID is required")
	}
	if r.PRNumber <= 0 {
		return nil, fmt.Errorf("codereview enqueue: PRNumber must be positive")
	}
	return json.Marshal(JobPayload{
		InstallationID: r.InstallationID,
		RepoFullName:   r.RepoFullName,
		PRNumber:       r.PRNumber,
		TicketID:       r.TicketID,
		AttemptID:      r.AttemptID,
	})
}
