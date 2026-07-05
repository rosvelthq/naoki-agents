package boot

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolvenaokifile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	ReadinessTimeout  time.Duration
	EnvironmentDomain string
	PublicBaseURL     string
}

type UseCase struct {
	cfg           Config
	environments  output.EnvironmentRepository
	tickets       output.TicketRepository
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	vcs           output.VCSProviderRegistry
	imageBuilds   output.RepoImageBuildRepository
	naokifileRes  resolvenaokifile.Service
	naokifilePars output.NaokifileParser
	projectEnvs   output.ProjectEnvRepository
	envResolver   declaredreqs.Service
	envProvider   output.EnvironmentsProvider
	shellSteps    interfaces.WorkspaceShellStepsService
	broadcast     interfaces.BroadcastService
}

func NewUseCase(
	cfg Config,
	environments output.EnvironmentRepository,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	vcs output.VCSProviderRegistry,
	imageBuilds output.RepoImageBuildRepository,
	naokifileRes resolvenaokifile.Service,
	naokifilePars output.NaokifileParser,
	projectEnvs output.ProjectEnvRepository,
	envResolver declaredreqs.Service,
	envProvider output.EnvironmentsProvider,
	shellSteps interfaces.WorkspaceShellStepsService,
	broadcast interfaces.BroadcastService,
) *UseCase {
	if cfg.ReadinessTimeout <= 0 {
		cfg.ReadinessTimeout = 5 * time.Minute
	}
	if environments == nil {
		panic("boot_environment: environment repository is required")
	}
	if tickets == nil {
		panic("boot_environment: ticket repository is required")
	}
	if trackers == nil {
		panic("boot_environment: ticket tracker repository is required")
	}
	if links == nil {
		panic("boot_environment: vcs repository link repository is required")
	}
	if installations == nil {
		panic("boot_environment: vcs installation repository is required")
	}
	if vcs == nil {
		panic("boot_environment: vcs provider registry is required")
	}
	if imageBuilds == nil {
		panic("boot_environment: repo image build repository is required")
	}
	if naokifileRes == nil {
		panic("boot_environment: naokifile resolver is required")
	}
	if naokifilePars == nil {
		panic("boot_environment: naokifile parser is required")
	}
	if projectEnvs == nil {
		panic("boot_environment: project env repository is required")
	}
	if envResolver == nil {
		panic("boot_environment: runtime env resolver is required")
	}
	if envProvider == nil {
		panic("boot_environment: environments provider is required")
	}
	if shellSteps == nil {
		panic("boot_environment: workspace shell steps service is required")
	}
	return &UseCase{
		cfg: cfg, environments: environments, tickets: tickets,
		trackers: trackers, links: links, installations: installations, vcs: vcs,
		imageBuilds: imageBuilds, naokifileRes: naokifileRes, naokifilePars: naokifilePars,
		projectEnvs: projectEnvs, envResolver: envResolver, envProvider: envProvider,
		shellSteps: shellSteps, broadcast: broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
