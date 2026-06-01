package sendinvite

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
)

// Response carries the terminal job log outcome for the worker adapter.
type Response struct {
	interfaces.UseCaseBaseResponse
	LogStatus job.LogStatus
	Note      string
}
