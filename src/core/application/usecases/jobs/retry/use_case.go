package retry

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type RetryJob struct {
	jobQueue   output.JobQueue
	logger     output.Logger
	maxRetries int
}

func NewRetryJob(jobQueue output.JobQueue, logger output.Logger, maxRetries int) *RetryJob {
	return &RetryJob{jobQueue: jobQueue, logger: logger, maxRetries: maxRetries}
}

func (uc *RetryJob) Execute(ctx context.Context, jobID string) error {
	j, err := uc.jobQueue.GetByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("get job: %w", err)
	}
	if j == nil {
		return fmt.Errorf("job %s not found", jobID)
	}

	if err := j.Retry(uc.maxRetries); err != nil {
		return fmt.Errorf("retry job: %w", err)
	}

	if err := uc.jobQueue.Update(ctx, j); err != nil {
		return fmt.Errorf("update job: %w", err)
	}

	uc.logger.Info("job requeued for retry",
		ports.F("job_id", jobID),
		ports.F("retry_count", j.RetryCount),
	)

	return nil
}
