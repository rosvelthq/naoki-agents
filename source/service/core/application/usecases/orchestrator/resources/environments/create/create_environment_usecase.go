package create

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/application/library/jobenqueue/supabasebranchprovision"
	"naokiagents/service/core/application/library/supabasepreview"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	EnvironmentDomain string
	PublicBaseURL     string
	TTL               time.Duration
}

type UseCase struct {
	images          interfaces.EnvironmentImagesService
	cfg             Config
	tickets         output.TicketRepository
	trackers        output.TicketTrackerRepository
	links           output.VCSRepositoryLinkRepository
	workspaces      interfaces.ExecWorkspaceResolver
	lifecycle       interfaces.EnvironmentLifecycleService
	runtimeSettings output.OrgRuntimeSettingsRepository
	supabase        interfaces.SupabaseIntegrationService
	jobs            interfaces.JobDispatchService
}

func (u *UseCase) WithRuntimeSettings(repo output.OrgRuntimeSettingsRepository) *UseCase {
	u.runtimeSettings = repo
	return u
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
	ready, pendingIDs, err := supabasepreview.Evaluate(assignments)
	if err != nil {
		return false, err
	}
	requests := make([]interfaces.JobEnqueueRequest, 0, len(pendingIDs))
	for _, assignmentID := range pendingIDs {
		requests = append(requests, supabasebranchprovision.JobRequest{
			JobConfiguration: jobenqueue.JobConfiguration{OrgID: organizationID},
			AssignmentID:     assignmentID,
		})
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
	workspaces interfaces.ExecWorkspaceResolver,
	lifecycle interfaces.EnvironmentLifecycleService,
	images interfaces.EnvironmentImagesService,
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
	if workspaces == nil {
		panic("create_environment: exec workspace resolver is required")
	}
	if lifecycle == nil {
		panic("create_environment: environment lifecycle service is required")
	}
	if images == nil {
		panic("create_environment: environment images service is required")
	}
	return &UseCase{
		images: images,
		cfg:    cfg, tickets: tickets,
		trackers: trackers, links: links, workspaces: workspaces, lifecycle: lifecycle,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
