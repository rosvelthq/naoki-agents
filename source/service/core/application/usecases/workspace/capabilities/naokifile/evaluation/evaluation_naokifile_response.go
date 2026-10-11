package evaluation

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Status job.LogStatus
	Note   string
	// LogTail is the smoke output of the failure that ended the evaluation,
	// already redacted upstream by smoke_image_execute. It is what the Lab
	// console shows instead of a bare FAILED. Empty when nothing ran a smoke.
	LogTail string
}
