package usecases

import (
	"naokiagents/core/application/usecases/jobs/retry"
	"naokiagents/core/ports/output"
)

type RetryJob = retry.RetryJob

func NewRetryJob(jobQueue output.JobQueue, logger output.Logger, maxRetries int) *RetryJob {
	return retry.NewRetryJob(jobQueue, logger, maxRetries)
}
