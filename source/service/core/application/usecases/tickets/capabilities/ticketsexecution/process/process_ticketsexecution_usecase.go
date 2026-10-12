// Package process runs the EXECUTION pre-loop step (setup, agent loop, diff).
// Flow: docs/source/service/flows/jobs/run-ticket-execution.md
package process

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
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
	"naokiagents/services/ecosystem"
)

// UseCase is the inbound entry for TICKETS_EXECUTION process.
// provisioner is what executing a ticket needs of the Ecosystems service: bring
// every workspace of the job up at once, act inside them, tear them down, and say
// what it honours. It is the tools host's Provisioner plus the two verbs this path
// adds, so one value satisfies both.
type provisioner interface {
	agentlooptools.Provisioner
	Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error)
	Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error
	Renew(ctx context.Context, ref ecosystem.EcosystemRef, ttl time.Duration) error
}

type UseCase struct {
	// ecosystems is the Ecosystems service. This use case was the last one that
	// case still provisions through the legacy port — it is the last one that
	// does — and already reads workspaces through the contract.
	ecosystems      provisioner
	environments    output.EnvironmentRepository
	runtimeSettings output.OrgRuntimeSettingsRepository
	lifecycle       interfaces.EnvironmentLifecycleService
	envBoot         environmentBootUC
	vcs             output.VCSProviderRegistry
	tickets         output.TicketRepository
	trackers        output.TicketTrackerRepository
	links           output.VCSRepositoryLinkRepository
	installations   output.VCSInstallationRepository
	imageBuilds     output.RepoImageBuildRepository
	events          output.TicketEventRepository
	projects        output.ProjectRepository
	naokifileRes    resolvenaokifile.Service
	naokifilePars   output.NaokifileParser
	envResolver     resolveenv.Service
	loop            agentloopsvc.AgentLoop
	broadcast       interfaces.BroadcastService
	workerActivity  interfaces.WorkerActivityService
	llm             output.LLMClient
	webSearch       output.WebSearchProvider
	webFetch        output.WebFetchProvider
	shellUC         *shellsteps.UseCase
	ticketMove      ticketmove.TicketMoveService
	promptResolver  promptresolver.Service
	deps            dependencyanalyzer.Service
	mcpProvider     output.MCPProvider
	mcpServers      interfaces.MCPServersService
	naokifileBuild  nfworkspace.BuildFunc
	log             output.Logger
}

func (u *UseCase) WithRuntimeSettings(repo output.OrgRuntimeSettingsRepository) *UseCase {
	u.runtimeSettings = repo
	return u
}

// environmentBootUC is the preview boot path (same as ENVIRONMENT_BOOT / evaluation).
type environmentBootUC interface {
	Execute(ctx context.Context, cmd bootenvironment.Command) (bootenvironment.Response, error)
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	ecosystems provisioner,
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
		ecosystems:     ecosystems,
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
