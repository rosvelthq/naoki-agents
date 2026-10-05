package ticketactionrun

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

// JobPayload is the JSON body for TICKET_ACTION_RUN.
type JobPayload struct {
	TicketID  string `json:"ticket_id"`
	RunID     string `json:"run_id"`
	AttemptID string `json:"attempt_id"`
}

// JobRequest enqueues a ticket action run job.
type JobRequest struct {
	jobenqueue.JobConfiguration
	TicketID  string
	RunID     string
	AttemptID string
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindTicketActionRun }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := fmt.Sprintf("attempt:%s:ticket_action_run:%s", r.AttemptID, r.RunID)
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
	if r.TicketID == "" {
		return nil, fmt.Errorf("ticketactionrun enqueue: TicketID is required")
	}
	if r.RunID == "" {
		return nil, fmt.Errorf("ticketactionrun enqueue: RunID is required")
	}
	if r.AttemptID == "" {
		return nil, fmt.Errorf("ticketactionrun enqueue: AttemptID is required")
	}
	return json.Marshal(JobPayload{
		TicketID:  r.TicketID,
		RunID:     r.RunID,
		AttemptID: r.AttemptID,
	})
}

// Unmarshal decodes a TICKET_ACTION_RUN payload (worker decode owner).
func Unmarshal(raw []byte) (JobPayload, error) {
	var p JobPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
