package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
)

type Response struct {
	interfaces.UseCaseBaseResult
	Status job.LogStatus
	Note   string
}
