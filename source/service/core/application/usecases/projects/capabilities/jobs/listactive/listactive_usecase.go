package listactive

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	queue output.JobQueue
}

func NewUseCase(queue output.JobQueue) *UseCase {
	return &UseCase{queue: queue}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
