package sendemail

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
	To      string
	From    string
	Subject string
	HTML    string
	Text    string
}

var _ interfaces.JobEnqueueRequest = JobRequest{}

func (JobRequest) Kind() job.Kind { return job.KindSendEmail }

func (r JobRequest) IdempotencyKey() string {
	return r.JobConfiguration.IdempotencyKeyOrDefaults("")
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(1)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	if strings.TrimSpace(r.CustomIdempotencyKey) == "" {
		return nil, fmt.Errorf("sendemail enqueue: CustomIdempotencyKey is required")
	}
	return json.Marshal(JobPayload{
		To:      r.To,
		From:    r.From,
		Subject: r.Subject,
		HTML:    r.HTML,
		Text:    r.Text,
	})
}
