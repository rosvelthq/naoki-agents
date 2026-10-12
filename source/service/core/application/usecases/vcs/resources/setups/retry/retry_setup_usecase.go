package retry

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase queues a failed repository setup again, on the same setup row and
// with the request the person originally made (template, name, visibility,
// installation), read back from the job that failed.
type UseCase struct {
	projects output.ProjectRepository
	setups   output.VCSLinkSetupRepository
	jobs     output.JobQueue
	dispatch interfaces.JobDispatchService
}

func NewUseCase(
	projects output.ProjectRepository,
	setups output.VCSLinkSetupRepository,
	jobs output.JobQueue,
	dispatch interfaces.JobDispatchService,
) *UseCase {
	return &UseCase{projects: projects, setups: setups, jobs: jobs, dispatch: dispatch}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
