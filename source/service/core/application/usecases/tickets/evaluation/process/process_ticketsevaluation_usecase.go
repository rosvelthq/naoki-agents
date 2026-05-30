// Package process runs an EVALUATION job end-to-end: boot per-repo environments,
// clone, inventory, single LLM evaluation, then disconnect the group.
//
// Flow: docs/source/service/flows/jobs/run-ticket-evaluation.md
package process

import (
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	"naokiagents/service/core/ports/output"
)

// Config is the static configuration for [UseCase]. It is injected once
// at bootstrap and shared across every Execute call.
type Config struct {
	EvalImage     string
	EvalModel     string
	CPUCores      float64
	MemoryBytes   uint64
	DiskSizeBytes uint64
}

const (
	DefaultEvalImage     = "docker.io/library/alpine:3.20"
	DefaultCPUCores      = 1.0
	DefaultMemoryBytes   = 1 << 30
	DefaultDiskSizeBytes = 2 << 30
)

func (c Config) withDefaults() Config {
	if c.EvalImage == "" {
		c.EvalImage = DefaultEvalImage
	}
	if c.CPUCores == 0 {
		c.CPUCores = DefaultCPUCores
	}
	if c.MemoryBytes == 0 {
		c.MemoryBytes = DefaultMemoryBytes
	}
	if c.DiskSizeBytes == 0 {
		c.DiskSizeBytes = DefaultDiskSizeBytes
	}
	return c
}

type UseCase struct {
	envProvider   output.EnvironmentsProvider
	vcs           output.VCSProviderRegistry
	loop          agentloopsvc.AgentLoop
	broadcast     interfaces.BroadcastService
	llm           output.LLMClient
	webSearch     output.WebSearchProvider
	webFetch      output.WebFetchProvider
	tickets       output.TicketRepository
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	ticketMove    ticketmove.TicketMoveService
	shellUC       *posix_shell_steps.UseCase
	cfg           Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	envProvider output.EnvironmentsProvider,
	vcs output.VCSProviderRegistry,
	loop agentloopsvc.AgentLoop,
	broadcast interfaces.BroadcastService,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	ticketMove ticketmove.TicketMoveService,
	shellUC *posix_shell_steps.UseCase,
	cfg Config,
) *UseCase {
	if shellUC == nil {
		shellUC = posix_shell_steps.NewUseCase()
	}
	return &UseCase{
		envProvider:   envProvider,
		vcs:           vcs,
		loop:          loop,
		broadcast:     broadcast,
		llm:           llm,
		webSearch:     webSearch,
		webFetch:      webFetch,
		tickets:       tickets,
		trackers:      trackers,
		links:         links,
		installations: installations,
		ticketMove:    ticketMove,
		shellUC:       shellUC,
		cfg:           cfg.withDefaults(),
	}
}
