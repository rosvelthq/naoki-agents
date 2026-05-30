// Package process runs the EXECUTION pre-loop step (setup, agent loop, diff).
// Flow: docs/source/service/flows/jobs/run-ticket-execution.md
package process

import (
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	resolveenv "naokiagents/service/core/application/services/projects"
	resolvenaokifile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	"naokiagents/service/core/ports/output"
)

// UseCase is the inbound entry for TICKETS_EXECUTION process.
type UseCase struct {
	envProvider   output.EnvironmentsProvider
	vcs           output.VCSProviderRegistry
	tickets       output.TicketRepository
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	imageBuilds   output.RepoImageBuildRepository
	events        output.TicketEventRepository
	naokifileRes  resolvenaokifile.Service
	naokifilePars output.NaokifileParser
	envResolver   resolveenv.Service
	projectEnvs   output.ProjectEnvRepository
	loop          agentloopsvc.AgentLoop
	broadcast     interfaces.BroadcastService
	llm           output.LLMClient
	webSearch     output.WebSearchProvider
	webFetch      output.WebFetchProvider
	shellUC       *posix_shell_steps.UseCase
	ticketMove    ticketmove.TicketMoveService
	log           output.Logger
	cfg           Config
}

// Config tunes image ref resolution for container boots.
type Config struct {
	ImageRefHost string
	ImageRefRepo string
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

func NewUseCase(
	envProvider output.EnvironmentsProvider,
	vcs output.VCSProviderRegistry,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	imageBuilds output.RepoImageBuildRepository,
	events output.TicketEventRepository,
	naokifileRes resolvenaokifile.Service,
	naokifilePars output.NaokifileParser,
	envResolver resolveenv.Service,
	projectEnvs output.ProjectEnvRepository,
	loop agentloopsvc.AgentLoop,
	broadcast interfaces.BroadcastService,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	shellUC *posix_shell_steps.UseCase,
	ticketMove ticketmove.TicketMoveService,
	cfg Config,
) *UseCase {
	if shellUC == nil {
		shellUC = posix_shell_steps.NewUseCase()
	}
	return &UseCase{
		envProvider:   envProvider,
		vcs:           vcs,
		tickets:       tickets,
		trackers:      trackers,
		links:         links,
		installations: installations,
		imageBuilds:   imageBuilds,
		events:        events,
		naokifileRes:  naokifileRes,
		naokifilePars: naokifilePars,
		envResolver:   envResolver,
		projectEnvs:   projectEnvs,
		loop:          loop,
		broadcast:     broadcast,
		llm:           llm,
		webSearch:     webSearch,
		webFetch:      webFetch,
		shellUC:       shellUC,
		ticketMove:    ticketMove,
		log:           output.Discard,
		cfg:           cfg,
	}
}

func (u *UseCase) WithLogger(l output.Logger) *UseCase {
	if l != nil {
		u.log = l
	}
	return u
}
