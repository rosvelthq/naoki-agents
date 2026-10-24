package boot

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolvenaokifile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

// Provisioner is what booting a preview environment needs of the Ecosystems
// service: bring every unit of the environment up at once, run commands in them,
// tear the whole thing down, and say what it can honour.
//
// Declaration is in the list because this use case sets three things a driver may
// not honour — a boot command, per-unit labels, and the DNS aliases a NAOKIFILE's
// secondary service slugs depend on — and a caller that must degrade reads the
// declaration instead of guessing. See unitSpecFor.
type Provisioner interface {
	Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error)
	Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error)
	Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error
	Declaration() ecosystem.Declaration
}

type Config struct {
	ReadinessTimeout  time.Duration
	EnvironmentDomain string
	PublicBaseURL     string
}

type UseCase struct {
	images        interfaces.EnvironmentImagesService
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
	envResolver   declaredreqs.Service
	ecosystems    Provisioner
	shellSteps    interfaces.WorkspaceShellStepsService
	broadcast     interfaces.BroadcastService
	previewLimits interfaces.PreviewLimitsService
}

// WithPreviewLimits adds resource admission after NAOKIFILE limits are resolved.
func (u *UseCase) WithPreviewLimits(limits interfaces.PreviewLimitsService) *UseCase {
	u.previewLimits = limits
	return u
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
	envResolver declaredreqs.Service,
	ecosystems Provisioner,
	shellSteps interfaces.WorkspaceShellStepsService,
	broadcast interfaces.BroadcastService,
	images interfaces.EnvironmentImagesService,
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
	if envResolver == nil {
		panic("boot_environment: runtime env resolver is required")
	}
	if ecosystems == nil {
		panic("boot_environment: ecosystems service is required")
	}
	if shellSteps == nil {
		panic("boot_environment: workspace shell steps service is required")
	}
	if images == nil {
		panic("boot_environment: environment images service is required")
	}
	return &UseCase{
		images: images,
		cfg:    cfg, environments: environments, tickets: tickets,
		trackers: trackers, links: links, installations: installations, vcs: vcs,
		imageBuilds: imageBuilds, naokifileRes: naokifileRes, naokifilePars: naokifilePars,
		envResolver: envResolver, ecosystems: ecosystems,
		shellSteps: shellSteps, broadcast: broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
