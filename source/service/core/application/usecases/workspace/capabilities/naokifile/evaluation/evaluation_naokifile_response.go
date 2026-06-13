package evaluation

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Status job.LogStatus
	Note   string
}
