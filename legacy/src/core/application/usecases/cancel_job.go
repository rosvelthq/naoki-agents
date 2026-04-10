package usecases

import (
	"naokiagents/core/application/usecases/jobs/cancel"
	"naokiagents/core/ports/output"
)

type CancelJob = cancel.CancelJob

func NewCancelJob(jobQueue output.JobQueue, logger output.Logger) *CancelJob {
	return cancel.NewCancelJob(jobQueue, logger)
}
