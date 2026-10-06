package evaluate

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var (
	ErrProjectNotFound = errors.New("project not found in this organization")
	ErrLinkNotFound    = errors.New("repository link not found")
)

type UseCase struct {
	projects    output.ProjectRepository
	links       output.VCSRepositoryLinkRepository
	queue       output.JobQueue
	jobDispatch interfaces.JobDispatchService
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	queue output.JobQueue,
	jobDispatch interfaces.JobDispatchService,
) *UseCase {
	if queue == nil {
		panic("evaluate: job queue is required")
	}
	if jobDispatch == nil {
		panic("evaluate: job dispatch service is required")
	}
	return &UseCase{projects: projects, links: links, queue: queue, jobDispatch: jobDispatch}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
