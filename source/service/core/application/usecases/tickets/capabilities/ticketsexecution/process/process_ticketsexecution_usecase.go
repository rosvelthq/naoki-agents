// Package process runs the EXECUTION pre-loop step (setup, agent loop, diff).
// Flow: docs/source/service/flows/jobs/run-ticket-execution.md
package process

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/services/promptresolver"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	resolvenaokifile "naokiagents/service/core/application/services/workspace"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

// UseCase is the inbound entry for TICKETS_EXECUTION process.
type UseCase struct {
	envProvider    pod.Driver
	environments   output.EnvironmentRepository
	lifecycle      interfaces.EnvironmentLifecycleService
	envBoot        environmentBootUC
	vcs            output.VCSProviderRegistry
	tickets        output.TicketRepository
	trackers       output.TicketTrackerRepository
	links          output.VCSRepositoryLinkRepository
	installations  output.VCSInstallationRepository
	imageBuilds    output.RepoImageBuildRepository
	events         output.TicketEventRepository
	projects       output.ProjectRepository
	naokifileRes   resolvenaokifile.Service
	naokifilePars  output.NaokifileParser
	envResolver    resolveenv.Service
	loop           agentloopsvc.AgentLoop
	broadcast      interfaces.BroadcastService
	workerActivity interfaces.WorkerActivityService
	llm            output.LLMClient
	webSearch      output.WebSearchProvider
	webFetch       output.WebFetchProvider
	shellUC        *shellsteps.UseCase
	ticketMove     ticketmove.TicketMoveService
	promptResolver promptresolver.Service
	deps           dependencyanalyzer.Service
	mcpProvider    output.MCPProvider
	mcpServers     interfaces.MCPServersService
	naokifileBuild nfworkspace.BuildFunc
	log            output.Logger
}

// environmentBootUC is the preview boot path (same as ENVIRONMENT_BOOT / evaluation).
type environmentBootUC interface {
	Execute(ctx context.Context, cmd bootenvironment.Command) (bootenvironment.Response, error)
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	envProvider pod.Driver,
	environments output.EnvironmentRepository,
	lifecycle interfaces.EnvironmentLifecycleService,
	envBoot environmentBootUC,
	vcs output.VCSProviderRegistry,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	imageBuilds output.RepoImageBuildRepository,
	events output.TicketEventRepository,
	projects output.ProjectRepository,
	naokifileRes resolvenaokifile.Service,
	naokifilePars output.NaokifileParser,
	envResolver resolveenv.Service,
	loop agentloopsvc.AgentLoop,
	broadcast interfaces.BroadcastService,
	workerActivity interfaces.WorkerActivityService,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	shellUC *shellsteps.UseCase,
	ticketMove ticketmove.TicketMoveService,
	promptResolver promptresolver.Service,
	deps dependencyanalyzer.Service,
) *UseCase {
	if shellUC == nil {
		shellUC = shellsteps.NewUseCase()
	}
	return &UseCase{
		envProvider:    envProvider,
		environments:   environments,
		lifecycle:      lifecycle,
		envBoot:        envBoot,
		vcs:            vcs,
		tickets:        tickets,
		trackers:       trackers,
		links:          links,
		installations:  installations,
		imageBuilds:    imageBuilds,
		events:         events,
		projects:       projects,
		naokifileRes:   naokifileRes,
		naokifilePars:  naokifilePars,
		envResolver:    envResolver,
		loop:           loop,
		broadcast:      broadcast,
		workerActivity: workerActivity,
		llm:            llm,
		webSearch:      webSearch,
		webFetch:       webFetch,
		shellUC:        shellUC,
		ticketMove:     ticketMove,
		promptResolver: promptResolver,
		deps:           deps,
		log:            output.Discard,
	}
}

func (u *UseCase) WithLogger(l output.Logger) *UseCase {
	if l != nil {
		u.log = l
	}
	return u
}

// WithNaokifileBuild gives the NAOKIFILE test tool a real image build. It takes
// the hook rather than the build usecase so this usecase does not depend on
// another one; composition adapts it with ToolBuildFunc. Without it the tool
// still mounts, but reports BUILD as unavailable rather than letting an
// unverified toolchain change through.
func (u *UseCase) WithNaokifileBuild(build nfworkspace.BuildFunc) *UseCase {
	u.naokifileBuild = build
	return u
}

// WithMCP enables the MCP meta-tools for this loop. Both must be non-nil
// for the tools to be injected (kill-switch: pass nil to disable).
func (u *UseCase) WithMCP(provider output.MCPProvider, servers interfaces.MCPServersService) *UseCase {
	u.mcpProvider = provider
	u.mcpServers = servers
	return u
}
