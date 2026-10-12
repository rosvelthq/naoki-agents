// Package process runs GIT_SYNC_BASE: boot ticket env → merge origin/<base> → close.
// On merge_conflict with resolve wired (Phase C): leave markers → agent → push → close.
package process

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

type previewRuntime interface {
	agentlooptools.Provisioner
	Renew(ctx context.Context, ref ecosystem.EcosystemRef, ttl time.Duration) error
}

// UseCase boots (or reuses) a ticket environment, merges the base branch into
// the exec branch without force-push, then always tears the environment down.
type UseCase struct {
	tickets    output.TicketRepository
	trackers   output.TicketTrackerRepository
	envs       output.EnvironmentRepository
	links      output.VCSRepositoryLinkRepository
	lifecycle  interfaces.EnvironmentLifecycleService
	envBoot    *bootenvironment.UseCase
	vcs        output.VCSProviderRegistry
	ecosystems previewRuntime

	// Phase C resolve (optional — without these, conflict aborts as Fase B).
	loop                 agentloopsvc.AgentLoop
	llm                  output.LLMClient
	resolveModel         string
	resolveMaxIterations int
	resolveMaxTokens     int
	resolveMaxWallClock  time.Duration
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
	ecosystems previewRuntime,
) *UseCase {
	if tickets == nil || trackers == nil || envs == nil || links == nil || lifecycle == nil || ecosystems == nil {
		panic("process gitsync: required dependency is nil")
	}
	return &UseCase{
		tickets:    tickets,
		trackers:   trackers,
		envs:       envs,
		links:      links,
		lifecycle:  lifecycle,
		envBoot:    envBoot,
		vcs:        vcs,
		ecosystems: ecosystems,
	}
}

// WithResolve enables W3809 Phase C agent resolve on merge_conflict.
func (u *UseCase) WithResolve(
	loop agentloopsvc.AgentLoop,
	llm output.LLMClient,
	model string,
	maxIterations, maxTokens int,
	maxWallClock time.Duration,
) *UseCase {
	u.loop = loop
	u.llm = llm
	u.resolveModel = model
	u.resolveMaxIterations = maxIterations
	u.resolveMaxTokens = maxTokens
	u.resolveMaxWallClock = maxWallClock
	return u
}
