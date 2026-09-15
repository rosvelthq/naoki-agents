// Package process runs GIT_SYNC_BASE: boot ticket env → merge origin/<base> → close.
package process

import (
	"naokiagents/service/core/application/interfaces"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

// UseCase boots (or reuses) a ticket environment, merges the base branch into
// the exec branch without force-push, then always tears the environment down.
type UseCase struct {
	tickets   output.TicketRepository
	trackers  output.TicketTrackerRepository
	envs      output.EnvironmentRepository
	links     output.VCSRepositoryLinkRepository
	lifecycle interfaces.EnvironmentLifecycleService
	envBoot   *bootenvironment.UseCase
	vcs       output.VCSProviderRegistry
	podDriver pod.Operator
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	envs output.EnvironmentRepository,
	links output.VCSRepositoryLinkRepository,
	lifecycle interfaces.EnvironmentLifecycleService,
	envBoot *bootenvironment.UseCase,
	vcs output.VCSProviderRegistry,
	podDriver pod.Operator,
) *UseCase {
	if tickets == nil || trackers == nil || envs == nil || links == nil || lifecycle == nil || podDriver == nil {
		panic("process gitsync: required dependency is nil")
	}
	return &UseCase{
		tickets:   tickets,
		trackers:  trackers,
		envs:      envs,
		links:     links,
		lifecycle: lifecycle,
		envBoot:   envBoot,
		vcs:       vcs,
		podDriver: podDriver,
	}
}
