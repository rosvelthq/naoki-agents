package listactive

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	queue output.JobQueue
	links output.VCSRepositoryLinkRepository
}

func NewUseCase(queue output.JobQueue, links output.VCSRepositoryLinkRepository) *UseCase {
	return &UseCase{queue: queue, links: links}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
