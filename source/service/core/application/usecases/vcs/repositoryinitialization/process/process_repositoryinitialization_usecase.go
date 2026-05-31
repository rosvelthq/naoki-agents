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

type Config struct {
	CPUCores      float64
	MemoryBytes   uint64
	DiskSizeBytes uint64
	SetupTimeout  time.Duration
	BuildTimeout  time.Duration
}

const (
	defaultCPUCores      = 2.0
	defaultMemoryBytes   = 4 << 30
	defaultDiskSizeBytes = 10 << 30
	defaultSetupTimeout  = 10 * time.Minute
	defaultBuildTimeout  = 15 * time.Minute
)

func (c Config) withDefaults() Config {
	if c.CPUCores == 0 {
		c.CPUCores = defaultCPUCores
	}
	if c.MemoryBytes == 0 {
		c.MemoryBytes = defaultMemoryBytes
	}
	if c.DiskSizeBytes == 0 {
		c.DiskSizeBytes = defaultDiskSizeBytes
	}
	if c.SetupTimeout == 0 {
		c.SetupTimeout = defaultSetupTimeout
	}
	if c.BuildTimeout == 0 {
		c.BuildTimeout = defaultBuildTimeout
	}
	return c
}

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
	cfg              Config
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
	cfg Config,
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
		cfg:              cfg.withDefaults(),
		log:              log,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
