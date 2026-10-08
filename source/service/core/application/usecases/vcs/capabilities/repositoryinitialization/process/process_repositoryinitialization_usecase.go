package process

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/ticketmove"
	buildimage "naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/bootstrap"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	"naokiagents/service/core/ports/output"
)

const (
	defaultSetupTimeout = 10 * time.Minute
	defaultBuildTimeout = 15 * time.Minute
)

type UseCase struct {
	templates        output.TemplateRepository
	installations    output.VCSInstallationRepository
	providerRegistry output.VCSProviderRegistry
	parser           output.NaokifileParser
	buildImage       *buildimage.UseCase
	bootstrap        *bootstrap.UseCase
	shellSteps       *shellsteps.UseCase
	repos            output.VCSRepositoryRepository
	links            output.VCSRepositoryLinkRepository
	naokifiles       output.NaokifileRepository
	txMgr            output.TxManager
	jobDispatch      interfaces.JobDispatchService
	log              output.Logger
	// Optional: when set, existing TODO+Naoki-assigned tickets in the project are
	// enqueued for evaluation after the repo link is committed.
	evalEnqueuer *ticketmove.EvalEnqueuer
	tickets      output.TicketRepository
	trackers     output.TicketTrackerRepository
	// Optional (WithSetups): the setup row the person watches, and the
	// broadcast that tells their app it moved.
	setups    output.VCSLinkSetupRepository
	broadcast interfaces.BroadcastService
}

func NewUseCase(
	templates output.TemplateRepository,
	installations output.VCSInstallationRepository,
	providerRegistry output.VCSProviderRegistry,
	parser output.NaokifileParser,
	buildImage *buildimage.UseCase,
	bootstrap *bootstrap.UseCase,
	shellSteps *shellsteps.UseCase,
	repos output.VCSRepositoryRepository,
	links output.VCSRepositoryLinkRepository,
	naokifiles output.NaokifileRepository,
	txMgr output.TxManager,
	jobDispatch interfaces.JobDispatchService,
	log output.Logger,
	evalEnqueuer *ticketmove.EvalEnqueuer,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
) *UseCase {
	return &UseCase{
		templates:        templates,
		installations:    installations,
		providerRegistry: providerRegistry,
		parser:           parser,
		buildImage:       buildImage,
		bootstrap:        bootstrap,
		shellSteps:       shellSteps,
		repos:            repos,
		links:            links,
		naokifiles:       naokifiles,
		txMgr:            txMgr,
		jobDispatch:      jobDispatch,
		log:              log,
		evalEnqueuer:     evalEnqueuer,
		tickets:          tickets,
		trackers:         trackers,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
