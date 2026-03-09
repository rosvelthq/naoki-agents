package usecases

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
)

// RetryJob re-enqueues a failed job, respecting max retries.
type RetryJob struct {
	queue      ports.JobQueue
	logger     ports.Logger
	maxRetries int
}

// NewRetryJob creates a new RetryJob use case.
func NewRetryJob(queue ports.JobQueue, logger ports.Logger, maxRetries int) *RetryJob {
	return &RetryJob{
		queue:      queue,
		logger:     logger,
		maxRetries: maxRetries,
	}
}

// Execute retries a failed job by ID.
func (r *RetryJob) Execute(ctx context.Context, jobID string) error {
	j, err := r.queue.GetByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("get job: %w", err)
	}
	if j == nil {
		return fmt.Errorf("job %s not found", jobID)
	}

	if err := j.Retry(r.maxRetries); err != nil {
		return fmt.Errorf("retry job: %w", err)
	}

	if err := r.queue.Update(ctx, j); err != nil {
		return fmt.Errorf("update job: %w", err)
	}

	r.logger.Info("job retried",
		ports.F("job_id", jobID),
		ports.F("retry_count", j.RetryCount))

	return nil
}
