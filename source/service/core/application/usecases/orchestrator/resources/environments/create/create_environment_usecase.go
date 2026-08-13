package create

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue/supabasebranchprovision"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolvenaokifile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	EnvironmentDomain string
	PublicBaseURL     string
	TTL               time.Duration
}

type UseCase struct {
	cfg           Config
	tickets       output.TicketRepository
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	vcs           output.VCSProviderRegistry
	imageBuilds   output.RepoImageBuildRepository
	naokifileRes  resolvenaokifile.Service
	naokifilePars output.NaokifileParser
	envResolver   declaredreqs.Service
	lifecycle     interfaces.EnvironmentLifecycleService
	supabase      interfaces.SupabaseIntegrationService
	jobs          interfaces.JobDispatchService
}

func (u *UseCase) WithSupabase(service interfaces.SupabaseIntegrationService, jobs interfaces.JobDispatchService) *UseCase {
	u.supabase = service
	u.jobs = jobs
	return u
}

func (u *UseCase) requestSupabaseBranches(ctx context.Context, organizationID, projectID, ticketID string) (bool, error) {
	if u.supabase == nil || u.jobs == nil {
		return true, nil
	}
	assignments, err := u.supabase.EnsureTicketAssignments(ctx, organizationID, projectID, ticketID)
	if err != nil {
		return false, err
	}
	ready := true
	requests := make([]interfaces.JobEnqueueRequest, 0, len(assignments))
	for _, assignment := range assignments {
		if assignment.Status == "ready" {
			continue
		}
		if assignment.Status == "failed" {
			switch assignment.LastErrorCode {
			case "needs_reconnect":
				return false, fmt.Errorf("Supabase integration needs to be reconnected")
			case "missing_permission":
				return false, fmt.Errorf("Supabase integration is missing permission to manage preview branches")
			case "resource_unlinked":
				return false, fmt.Errorf("Supabase integration resource is unlinked")
			}
		}
		ready = false
		requests = append(requests, supabasebranchprovision.JobRequest{AssignmentID: assignment.ID})
	}
	if len(requests) > 0 {
		if _, err := u.jobs.Enqueue(ctx, requests...); err != nil {
			return false, err
		}
	}
	return ready, nil
}

func NewUseCase(
	cfg Config,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	vcs output.VCSProviderRegistry,
	imageBuilds output.RepoImageBuildRepository,
	naokifileRes resolvenaokifile.Service,
	naokifilePars output.NaokifileParser,
	envResolver declaredreqs.Service,
	lifecycle interfaces.EnvironmentLifecycleService,
) *UseCase {
	if cfg.TTL <= 0 {
		cfg.TTL = 24 * time.Hour
	}
	if tickets == nil {
		panic("create_environment: ticket repository is required")
	}
	if trackers == nil {
		panic("create_environment: ticket tracker repository is required")
	}
	if links == nil {
		panic("create_environment: vcs repository link repository is required")
	}
	if installations == nil {
		panic("create_environment: vcs installation repository is required")
	}
	if vcs == nil {
		panic("create_environment: vcs provider registry is required")
	}
	if imageBuilds == nil {
		panic("create_environment: repo image build repository is required")
	}
	if naokifileRes == nil {
		panic("create_environment: naokifile resolver is required")
	}
	if naokifilePars == nil {
		panic("create_environment: naokifile parser is required")
	}
	if envResolver == nil {
		panic("create_environment: runtime env resolver is required")
	}
	if lifecycle == nil {
		panic("create_environment: environment lifecycle service is required")
	}
	return &UseCase{
		cfg: cfg, tickets: tickets,
		trackers: trackers, links: links, installations: installations, vcs: vcs,
		imageBuilds: imageBuilds, naokifileRes: naokifileRes, naokifilePars: naokifilePars,
		envResolver: envResolver, lifecycle: lifecycle,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
