package process

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	orchestration "naokiagents/service/core/application/services/orchestration"
	"naokiagents/service/core/application/usecases/workspace/bootstrap"
	build_image "naokiagents/service/core/application/usecases/workspace/build_image"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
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
	buildImage       *build_image.UseCase
	bootstrap        *bootstrap.UseCase
	shellSteps       *posix_shell_steps.UseCase
	repos            output.VCSRepositoryRepository
	links            output.VCSRepositoryLinkRepository
	txMgr            output.TxManager
	enqueueEval      orchestration.Service
	log              output.Logger
}

func NewUseCase(
	templates output.TemplateRepository,
	installations output.VCSInstallationRepository,
	providerRegistry output.VCSProviderRegistry,
	parser output.NaokifileParser,
	buildImage *build_image.UseCase,
	bootstrap *bootstrap.UseCase,
	shellSteps *posix_shell_steps.UseCase,
	repos output.VCSRepositoryRepository,
	links output.VCSRepositoryLinkRepository,
	txMgr output.TxManager,
	enqueueEval orchestration.Service,
	log output.Logger,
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
		txMgr:            txMgr,
		enqueueEval:      enqueueEval,
		log:              log,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
